package correction

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// With tense=off, a chat keeps a mark on a verb only if the sentence decides the form of the verb.
func TestChatLimitsKeepRequiredVerbForms(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		text, edit, rule string
		marked           bool
	}{
		// after a modal or a form of "do"
		{"Can you checked the second file?", "checked>check", "VBN_VB", true},
		{"If this fails, I will reverted it.", "reverted>revert", "VBN_VB", true},
		{"We should not merged it.", "merged>merge", "VBD_VB", true},
		{"Did he went back?", "went>go", "VBD_VB", true},
		{"I didn't knew this.", "knew>know", "VBD_VB", true},
		{"i didnt knew this", "knew>know", "VBD_VB", true},
		{"I didn’t knew this.", "knew>know", "VBD_VB", true},
		{"Does it worked for you?", "worked>work", "VBN_VB", true},
		{"I'll sent it", "sent>send", "VBN_VB", true},
		{"I can't just restarted it", "restarted>restart", "VBD_VB", true},
		// after "to"
		{"Set it for me to ordered again.", "ordered>order", "VBN_VB", true},
		{"I want to went there.", "went>go", "VBD_VB", true},
		// after a form of "be"
		{"He is work on it.", "work>working", "VB_VBG", true},
		{"They're wait for it.", "wait>waiting", "VB_VBG", true},
		{"Is he work on it?", "work>working", "VB_VBG", true},
		{"It was send to me.", "send>sent", "VB_VBN", true},
		{"It will be send tomorrow.", "send>sent", "VB_VBN", true},
		// after a form of "have"
		{"I haven't ran the tests.", "ran>run", "VBD_VBN", true},
		{"I've already wrote it.", "wrote>written", "VBD_VBN", true},
		{"Have you saw it?", "saw>seen", "VBD_VBN", true},
		{"I have send it.", "send>sent", "VB_VBN", true},
		// without an auxiliary
		{"I seen it on the first run.", "seen>saw", "VBN_VBD", true},
		{"He send it to me.", "send>sent", "VB_VBN", true},
		{"and then she send it", "send>sent", "VB_VBD", true},
		// the writer tells the time
		{"Yesterday I go back to it.", "go>went", "VB_VBD", true},
		{"I send him the file two days ago.", "send>sent", "VB_VBD", true},
		{"Last week we send it.", "send>sent", "VB_VBN", true},
		{"Two days ago I send it.", "send>sent", "VB_VBN", true},

		// the writer decides the time
		{"I go there and it was closed", "go>went", "VB_VBD", false},
		{"I just send you the wrong file.", "send>sent", "VB_VBN", false},
		{"It worked until I change the port.", "change>changed", "VB_VBN", false},
		{"ask them", "ask>asked", "VB_VBD", false},
		{"I go back. Yesterday was fine.", "go>went", "VB_VBD", false},
		{"Look at the last file I send.", "send>sent", "VB_VBN", false},
		{"We checked it.", "checked>check", "VBD_VB", false},
		{"It failed due to updated rules.", "updated>update", "VBN_VB", false},
		{"I want you to working hours.", "working>work", "VBG_VB", false},
		{"to updated rules", "updated>update", "VBN_VB", false},
		{"Keep build logs.", "build>building", "VB_VBG", false},
		// The program must not read an order as the past.
		{"I reloaded the tab, take over again.", "take>took", "VB_VBD", false},
		{"If you did not stop the job", "stop>stopped", "VB_VBN", false},
		{"Anything you can be working on?", "working>work", "VBG_VB", false},
		{"Have it send the report from yesterday.", "send>sent", "VB_VBN", false},
		{"Make sure they send the report we made yesterday.", "send>sent", "VB_VBD", false},
		{"You send me the report we made yesterday.", "send>sent", "VB_VBD", false},
		{"I get the same error as yesterday.", "get>got", "VB_VBD", false},
		{"I get the same error as last time.", "get>got", "VB_VBD", false},
		{"I get the same error as two days ago.", "get>got", "VB_VBD", false},
		{"Use the script we wrote yesterday and have it send the report.", "send>sent", "VB_VBN", false},
		{"Set it to disabled.", "disabled>disable", "VBN_VB", false},
		{"Does running this help?", "running>run", "VBG_VB", false},
		{"I have run the tests.", "run>ran", "VB_VBD", false},
		{"I need the report from yesterday.", "need>needed", "VB_VBD", false},
		{"I need the report we made yesterday.", "need>needed", "VB_VBD", false},
		// another word has the verb
		{"have it send a message", "send>sent", "VB_VBN", false},
		{"I had them add a test", "add>added", "VB_VBN", false},
		{"make him send it", "send>sent", "VB_VBN", false},
		{"All you can do is wait for it.", "wait>waiting", "VB_VBG", false},
		{"All you need to do now is restart it.", "restart>restarting", "VB_VBG", false},
		{"I can, and we checked it.", "checked>check", "VBD_VB", false},
		{"Do what you can I checked the rest.", "checked>check", "VBN_VB", false},
		{"The one that is good work here.", "work>working", "VB_VBG", false},
		{"Have you seen it?", "seen>saw", "VBN_VBD", false},
		{"I've never seen it.", "seen>saw", "VBN_VBD", false},
		{"How many times have you seen it?", "seen>saw", "VBN_VBD", false},
	} {
		t.Run(tc.text, func(t *testing.T) {
			t.Parallel()
			original, replacement, _ := strings.Cut(tc.edit, ">")
			start := strings.Index(tc.text, original)
			edit := Suggestion{
				Span: Span{Start: start, End: start + len(original)}, Replacement: replacement,
				Model: ModelGECToR, RuleID: "GECTOR_TRANSFORM_VERB_" + tc.rule, Confidence: .9,
			}
			var want []string
			if tc.marked {
				want = []string{replacement}
			}
			for limit, want := range map[float64][]string{.85: want, .95: nil} {
				svc := NewService(fakePB{}, []Corrector{fakeCorrector{name: string(ModelGECToR), sugs: []Suggestion{edit}}},
					nil, &fakeStore{}, "m", fastPolicy())
				svc.SetGECToRChatMinConfidence(GECToRChatLimits{GECToRForm: limit, GECToRTense: GECToRKindOff})
				var previews []Correction
				final, err := svc.CorrectStaged(t.Context(), Request{Text: tc.text, Source: SourceOpenCode}, func(preview Correction) {
					previews = append(previews, preview)
				})
				require.NoError(t, err)
				require.ElementsMatch(t, want, replacementsOf(previews[len(previews)-1]), "preview, limit %v", limit)
				require.ElementsMatch(t, want, replacementsOf(final), "final response, limit %v", limit)
			}
		})
	}
}
