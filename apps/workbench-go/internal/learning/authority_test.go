package learning

import (
	"strings"
	"testing"
)

func TestAuthorityLabelsAndSorting(t *testing.T) {
	for _, a := range []Authority{
		AuthorityOfficialSyllabus, AuthorityOfficialTextbook, AuthorityAuthorityPublisher,
		AuthorityUniversity, AuthorityCommunity, AuthorityAIGenerated, AuthorityUnknown,
	} {
		if AuthorityLabel(a) == "" || AuthorityRank(a) <= 0 {
			t.Fatalf("authority label/rank missing for %s", a)
		}
	}
	if _, err := NormalizeCandidate(Candidate{Title: "x", URL: "https://example.com", Authority: "bogus"}); err == nil {
		t.Fatal("unknown authority should fail")
	}
	candidates := []Candidate{
		{Title: "社区帖", URL: "https://example.com/c", Authority: AuthorityCommunity, PublishedAt: 300},
		{Title: "官方大纲", URL: "https://example.com/a", Authority: AuthorityOfficialSyllabus, PublishedAt: 100},
		{Title: "教材", URL: "https://example.com/b", Authority: AuthorityOfficialTextbook, PublishedAt: 200},
	}
	sorted := SortCandidates(candidates)
	if sorted[0].Title != "官方大纲" || sorted[1].Title != "教材" || sorted[2].Title != "社区帖" {
		t.Fatalf("sort order: %+v", sorted)
	}
}

func TestCandidatePromptAndParse(t *testing.T) {
	system, user, err := BuildCandidatePrompt("会计分录", "中级会计", "2026 官方大纲", []string{"example.edu.cn", "example.org"})
	if err != nil {
		t.Fatalf("build prompt: %v", err)
	}
	if !strings.Contains(system, "不得编造") || !strings.Contains(system, "official_syllabus") || !strings.Contains(system, "最多 8 项") {
		t.Fatalf("system prompt: %s", system)
	}
	if !strings.Contains(user, "学习缺口：会计分录") || !strings.Contains(user, "大纲来源：2026 官方大纲") || !strings.Contains(user, "example.edu.cn") {
		t.Fatalf("user prompt: %s", user)
	}
	if _, _, err := BuildCandidatePrompt("  ", "", "", nil); err == nil {
		t.Fatal("empty gap should fail")
	}

	parsed, err := ParseCandidates("```json\n[" +
		`{"title":" 官方大纲 ","url":"https://Example.com/outline#x","publisher":" 考试院 ","authority":"official_syllabus","publishedAt":100,"confirmed":true},` +
		`{"title":"教材","url":"https://example.com/book","authority":"official_textbook"}` +
		"]\n```")
	if err != nil {
		t.Fatalf("parse candidates: %v", err)
	}
	if len(parsed) != 2 || parsed[0].Title != "官方大纲" || parsed[0].URL != "https://example.com/outline" ||
		parsed[0].Publisher != "考试院" || parsed[0].Confirmed || parsed[1].Title != "教材" {
		t.Fatalf("parsed candidates: %+v", parsed)
	}
	empty, err := ParseCandidates("[]")
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty candidates: %+v %v", empty, err)
	}
	for _, bad := range []string{
		"",
		"not json",
		`[{"title":"x","url":"javascript:alert(1)","authority":"official_syllabus"}]`,
		`[{"title":"","url":"https://example.com","authority":"official_syllabus"}]`,
		`[{"title":"x","url":"https://example.com","authority":"bogus"}]`,
		`[{"title":"x","url":"https://example.com","authority":"official_syllabus","publishedAt":-1}]`,
	} {
		if got, err := ParseCandidates(bad); err == nil {
			t.Fatalf("expected error for %q, got %+v", bad, got)
		}
	}
	tooMany := "[" + strings.Repeat(`{"title":"x","url":"https://example.com","authority":"official_syllabus"},`, 9)
	tooMany = strings.TrimSuffix(tooMany, ",") + "]"
	if _, err := ParseCandidates(tooMany); err == nil {
		t.Fatal("more than 8 candidates should fail")
	}
}
