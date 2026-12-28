import { useEffect, useMemo, useRef } from "react";
import type { Note } from "../../domain/note";
import { extractNoteReferences, referenceStatus } from "../../domain/noteReference";
import {
  inQuietHours,
  markSystemReviewNotificationAttempted,
  reviewReminders,
  shouldDeliverSystemReviewNotification,
  type ReviewReminder,
  type ReviewSchedule,
} from "../../domain/reviewReminder";
import type { RawMaterial } from "./backupRestore";

export interface UseReviewNotificationsParams {
  inShell: () => boolean;
  loading: boolean;
  notesLoaded: boolean;
  projectIndexStatus: "loading" | "ready" | "error" | "unavailable";
  goals: Parameters<typeof reviewReminders>[0]["goals"];
  notes: Note[];
  noteKbIndex: Record<string, unknown>;
  materials: RawMaterial[];
  reviewSchedule: ReviewSchedule;
  noteProjectIndex: Map<string, string[]>;
  activeProjectIds: Set<string>;
  updateReviewSchedule: (next: ReviewSchedule) => Promise<boolean>;
}

/**
 * 汇总过期/失效引用与回顾提醒，并在后台定时投递系统通知（含周期闩锁）。
 */
export function useReviewNotifications({
  inShell,
  loading,
  notesLoaded,
  projectIndexStatus,
  goals,
  notes,
  noteKbIndex,
  materials,
  reviewSchedule,
  noteProjectIndex,
  activeProjectIds,
  updateReviewSchedule,
}: UseReviewNotificationsParams): {
  staleReferenceList: Array<{ noteId: string; title: string; status: "changed" | "missing" }>;
  actionableReviewReminders: ReviewReminder[];
  reviewRemindersReady: boolean;
} {
  const staleReferenceList = useMemo(() => {
    const sources = new Map<string, { id: string; title: string; bodyMd: string; kind: "note" | "material" }>();
    for (const n of notes) {
      sources.set(n.id, { id: n.id, title: n.title, bodyMd: n.bodyMd, kind: "note" });
    }
    for (const m of materials) {
      sources.set(m.id, { id: m.id, title: m.title, bodyMd: m.rawText, kind: "material" });
    }
    const out: Array<{ noteId: string; title: string; status: "changed" | "missing" }> = [];
    for (const note of notes) {
      for (const ref of extractNoteReferences(note.bodyMd)) {
        const status = referenceStatus(ref, sources);
        if (status !== "ok") out.push({ noteId: ref.noteId, title: ref.title, status });
      }
    }
    return out;
  }, [notes, materials]);

  const actionableReviewReminders = useMemo(
    () =>
      reviewReminders({
        goals,
        notes,
        filedNoteIds: notesLoaded ? new Set(Object.keys(noteKbIndex)) : undefined,
        materials,
        staleReferences: staleReferenceList,
        projectScope: reviewSchedule.projectScope,
        noteProject: noteProjectIndex,
        activeProjectIds,
      }),
    [goals, notes, notesLoaded, noteKbIndex, materials, staleReferenceList, reviewSchedule.projectScope, noteProjectIndex, activeProjectIds],
  );

  const reviewRemindersReady = !loading && notesLoaded && projectIndexStatus === "ready";
  const notificationCheckInFlight = useRef(false);
  const notificationSnapshot = useRef<{
    schedule: ReviewSchedule;
    reminders: ReviewReminder[];
    ready: boolean;
    saveSchedule: (next: ReviewSchedule) => Promise<boolean>;
  }>({
    schedule: reviewSchedule,
    reminders: actionableReviewReminders,
    ready: reviewRemindersReady,
    saveSchedule: updateReviewSchedule,
  });
  notificationSnapshot.current = {
    schedule: reviewSchedule,
    reminders: actionableReviewReminders,
    ready: reviewRemindersReady,
    saveSchedule: updateReviewSchedule,
  };

  useEffect(() => {
    let active = true;
    const isDocumentVisible = () => document.visibilityState === "visible";
    const checkForSystemReviewNotification = async () => {
      if (!active || notificationCheckInFlight.current) return;
      const initial = notificationSnapshot.current;
      if (
        !initial.ready ||
        !shouldDeliverSystemReviewNotification({
          inShell: inShell(),
          documentVisible: isDocumentVisible(),
          reminders: initial.reminders.length,
          schedule: initial.schedule,
          now: Date.now(),
        })
      ) {
        return;
      }

      notificationCheckInFlight.current = true;
      try {
        const { isPermissionGranted, sendNotification } = await import("../../shell/bridge/notifications");
        if (!active || isDocumentVisible()) return;
        const current = notificationSnapshot.current;
        const now = Date.now();
        if (
          !current.ready ||
          !shouldDeliverSystemReviewNotification({
            inShell: inShell(),
            documentVisible: isDocumentVisible(),
            reminders: current.reminders.length,
            schedule: current.schedule,
            now,
          })
        ) {
          return;
        }
        if (!(await isPermissionGranted())) return;
        const next = markSystemReviewNotificationAttempted(current.schedule, now);
        if (next.lastNotificationAt === current.schedule.lastNotificationAt) return;
        // 先持久化周期闩锁，再投递系统通知；进程重启或 React 重挂载不会重复发送。
        if (!(await current.saveSchedule(next))) return;
        const latest = notificationSnapshot.current;
        if (
          !active ||
          isDocumentVisible() ||
          !latest.ready ||
          latest.reminders.length === 0 ||
          !latest.schedule.systemNotificationsEnabled ||
          latest.schedule.frequency === "off" ||
          latest.schedule.paused ||
          inQuietHours(latest.schedule, Date.now())
        ) {
          return;
        }
        await sendNotification({
          title: "KnowFlick · 回顾提醒",
          body: "有可处理事项。打开 KnowFlick 查看回顾清单。",
        });
      } catch (err) {
        console.warn("[回顾通知] 系统通知投递失败：", err);
      } finally {
        notificationCheckInFlight.current = false;
      }
    };
    void checkForSystemReviewNotification();
    const timer = window.setInterval(() => void checkForSystemReviewNotification(), 60_000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [inShell]);

  return { staleReferenceList, actionableReviewReminders, reviewRemindersReady };
}
