export interface ProjectKnowledgeScope {
  cardIds: readonly string[];
  noteIds: readonly string[];
}

export interface ChatMessage {
  role: "user" | "assistant";
  content: string;
  /**
   * 引用：只留 id 与当时的标题。整张卡存进来会在卡片被删后指向不存在的条目。
   * `kind` 区分卡片与笔记——笔记段落同样进上下文（R2 分块召回），
   * 也同样要能回原件（R4 退出门槛「每个引用可回原件」）。
   */
  cited?: Array<{ id: string; headline: string; kind?: "card" | "note" }>;
  /** 本次回答显式使用的个人记忆 ID；后续请求会重新核对当前授权状态。 */
  memoryClaimIds?: string[];
  memoryScopeLabel?: string;
  /** 知识范围也要跟随对话持久化，切换范围时不可把旧范围回答带入上下文。 */
  knowledgeScopeId?: string;
  knowledgeScopeLabel?: string;
}

export function artifactInProjectKnowledgeScope(
  artifact: { sourceCardIds?: string[]; sourceNoteIds?: string[] },
  scope: { cardIds: ReadonlySet<string>; noteIds: ReadonlySet<string> },
): boolean {
  const sourceCardIds = artifact.sourceCardIds ?? [];
  const sourceNoteIds = artifact.sourceNoteIds ?? [];
  const allSources = [...sourceCardIds, ...sourceNoteIds];
  return allSources.length > 0 &&
    sourceCardIds.every((id) => scope.cardIds.has(id)) &&
    sourceNoteIds.every((id) => scope.noteIds.has(id));
}

/** Only construct a model context after this specific question has explicit consent. */
export function buildProfileMemoryPromptContext(
  claims: Array<{ id: string; content: string }>,
  consented: boolean,
  scopeLabel = "全局",
): { claims: Array<{ id: string; content: string }>; promptContext: string; memoryClaimIds: string[]; scopeLabel: string } {
  const selected = consented ? claims : [];
  return {
    claims: selected,
    promptContext: selected.length > 0
      ? `【本次用户明确允许提供给当前模型的已确认个人记忆】\n记忆范围：${JSON.stringify(scopeLabel)}\n记忆内容：${JSON.stringify(selected.map((claim) => claim.content))}\n\n`
      : "",
    memoryClaimIds: selected.map((claim) => claim.id),
    scopeLabel,
  };
}

/** Keep memory-backed answers in follow-up context only with fresh consent and all claims still available. */
export function buildFollowUpHistory(
  messages: readonly ChatMessage[],
  includeProfileMemory: boolean,
  availableProfileMemoryIds: ReadonlySet<string>,
  consentedMemoryClaimIds: ReadonlySet<string> = includeProfileMemory ? availableProfileMemoryIds : new Set(),
  knowledgeScopeId = "",
): Array<{ role: ChatMessage["role"]; content: string }> {
  return messages
    .slice(1)
    .filter((message) => {
      if ((message.knowledgeScopeId ?? "") !== knowledgeScopeId) return false;
      if (!message.memoryClaimIds?.length) return true;
      return includeProfileMemory && message.memoryClaimIds.every((id) => availableProfileMemoryIds.has(id) && consentedMemoryClaimIds.has(id));
    })
    .slice(-4)
    .map(({ role, content }) => ({ role, content: content.slice(0, 1500) }));
}

export function buildKnowledgeChatRequestBody(input: {
  model: string;
  systemPrompt: string;
  cardContext: string;
  noteContext: string;
  artifactContext: string;
  profileMemoryPrompt: ReturnType<typeof buildProfileMemoryPromptContext>;
  question: string;
  priorMessages: readonly ChatMessage[];
  includeProfileMemory: boolean;
  availableProfileMemoryIds: ReadonlySet<string>;
  knowledgeScopeId?: string;
}): string {
  const userPrompt =
    `【知识库参考卡片】:\n${input.cardContext || "暂无相关卡片"}\n\n` +
    (input.noteContext ? `【笔记原文段落（语义检索命中）】:\n${input.noteContext}\n\n` : "") +
    (input.artifactContext ? `【已保存的产物（用户自己沉淀的结论）】:\n${input.artifactContext}\n\n` : "") +
    input.profileMemoryPrompt.promptContext +
    `【用户问题】: ${input.question}`;
  const historyTurns = buildFollowUpHistory(
    input.priorMessages,
    input.includeProfileMemory,
    input.availableProfileMemoryIds,
    new Set(input.profileMemoryPrompt.memoryClaimIds),
    input.knowledgeScopeId ?? "",
  );
  return JSON.stringify({
    model: input.model || "deepseek-chat",
    messages: [
      { role: "system", content: input.systemPrompt },
      ...historyTurns,
      { role: "user", content: userPrompt },
    ],
    temperature: 0.5,
  });
}

const CHAT_STORE_KEY = "knowflick.workspace.chat";
/** 只留最近这些轮次：问答是即时应用，不需要把整部历史堆在浏览器存储里。 */
const CHAT_STORE_LIMIT = 40;

export const greetingMessage: ChatMessage = {
  role: "assistant",
  content: "你好！我是你的知识库助手。我会基于你收集的卡片检索事实，回答你的提问并指出引用来源。",
};

/** 读回上一次的对话；旧格式整张卡片对象按 id/headline 提取。 */
export function loadChat(): ChatMessage[] {
  try {
    const raw = localStorage.getItem(CHAT_STORE_KEY);
    if (!raw) return [greetingMessage];
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) return [greetingMessage];
    const messages = parsed.flatMap((item): ChatMessage[] => {
      if (!item || typeof item !== "object") return [];
      const row = item as Record<string, unknown>;
      const role = row.role === "user" || row.role === "assistant" ? row.role : null;
      if (!role || typeof row.content !== "string" || !row.content.trim()) return [];
      const cited = Array.isArray(row.cited)
        ? row.cited.flatMap((item): Array<{ id: string; headline: string; kind?: "card" | "note" }> => {
          if (!item || typeof item !== "object") return [];
          const cite = item as Record<string, unknown>;
          if (typeof cite.id !== "string" || !cite.id) return [];
          return [{
            id: cite.id,
            headline: typeof cite.headline === "string" ? cite.headline : "未命名条目",
            kind: cite.kind === "note" ? "note" : "card",
          }];
        })
        : undefined;
      const memoryClaimIds = Array.isArray(row.memoryClaimIds)
        ? row.memoryClaimIds.filter((id): id is string => typeof id === "string" && id.length > 0)
        : undefined;
      const memoryScopeLabel = typeof row.memoryScopeLabel === "string" ? row.memoryScopeLabel : undefined;
      const knowledgeScopeId = typeof row.knowledgeScopeId === "string" ? row.knowledgeScopeId : undefined;
      const knowledgeScopeLabel = typeof row.knowledgeScopeLabel === "string" ? row.knowledgeScopeLabel : undefined;
      return [{ role, content: row.content, cited, memoryClaimIds, memoryScopeLabel, knowledgeScopeId, knowledgeScopeLabel }];
    });
    return messages.length ? messages : [greetingMessage];
  } catch {
    return [greetingMessage];
  }
}

export function saveChat(messages: ChatMessage[]): void {
  try {
    localStorage.setItem(CHAT_STORE_KEY, JSON.stringify(messages.slice(-CHAT_STORE_LIMIT)));
  } catch {
    // 存储满了就放弃持久化：对话仍在内存里，不该因此打断问答。
  }
}
