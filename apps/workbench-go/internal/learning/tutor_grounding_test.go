package learning

import (
	"reflect"
	"testing"
)

// 引用评测夹具（本地可复跑）：回答中的「[来源：标题]」必须能对上实际提供的参考资料。
func TestUnsupportedTutorCitationsEvalSet(t *testing.T) {
	sources := []TutorSource{
		{Title: "教材第一章", Excerpt: "流动资产定义"},
		{Title: "  ", Excerpt: "无标题资料默认记为未命名资料"},
	}
	cases := []struct {
		name   string
		answer string
		want   []string
	}{
		{name: "无引用", answer: "结论：见教材。", want: nil},
		{name: "精确匹配来源", answer: "见 [来源：教材第一章]。", want: nil},
		{name: "多个匹配", answer: "[来源：教材第一章] 与 [来源：未命名资料]", want: nil},
		{name: "编造来源被识别", answer: "[来源：不存在的书]", want: []string{"不存在的书"}},
		{name: "重复编造只报一次", answer: "[来源：假资料] [来源：假资料] [来源：教材第一章]", want: []string{"假资料"}},
		{name: "空白引用视为无效", answer: "[来源：   ]", want: []string{""}},
	}
	for _, tc := range cases {
		got := UnsupportedTutorCitations(tc.answer, sources)
		if !reflect.DeepEqual(got, tc.want) && !(len(got) == 0 && len(tc.want) == 0) {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	// 没有任何参考资料时，任何来源引用都是编造。
	if got := UnsupportedTutorCitations("见 [来源：教材]", nil); len(got) != 1 || got[0] != "教材" {
		t.Fatalf("无资料时引用应被识别：%v", got)
	}
}
