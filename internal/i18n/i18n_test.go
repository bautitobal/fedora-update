package i18n

import "testing"

func TestLocalePrecedence(t *testing.T) {
	for _, tc := range []struct{ all, messages, lang, language, want string }{{"", "", "es_AR.UTF-8", "", "es"}, {"C", "es_AR.UTF-8", "es_AR.UTF-8", "es", "en"}, {"en_US.UTF-8", "es_AR.UTF-8", "es_AR.UTF-8", "es", "en"}, {"", "es_ES.UTF-8", "en_US.UTF-8", "", "es"}, {"", "", "de_DE.UTF-8", "", "en"}, {"C.UTF-8", "", "es_AR.UTF-8", "es", "en"}} {
		t.Setenv("LC_ALL", tc.all)
		t.Setenv("LC_MESSAGES", tc.messages)
		t.Setenv("LANG", tc.lang)
		t.Setenv("LANGUAGE", tc.language)
		if got := Detect("auto"); string(got) != tc.want {
			t.Fatalf("%+v: %s", tc, got)
		}
	}
}
func TestOverrideAndCatalog(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	if Detect("es") != "es" {
		t.Fatal("override")
	}
	for key, pair := range catalog {
		if pair[0] == "" || pair[1] == "" {
			t.Fatal(key)
		}
	}
}
