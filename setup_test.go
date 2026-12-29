package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n/i18ntest"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

type setupSite struct {
	url    string
	header http.Header
	answer string
	err    error
	status int
}

func (s *setupSite) getJSON(_ context.Context, address string, header http.Header, into any) (int, error) {
	s.url, s.header = address, header
	if s.err != nil || into == nil {
		return s.status, s.err
	}
	return s.status, json.Unmarshal([]byte(s.answer), into)
}

func TestTheRegisteredSetupIsValid(t *testing.T) {
	plugins := plugin.Default.Plugins()
	found := false
	for index := range plugins {
		if plugins[index].Manifest.Kind != gatewayKind {
			continue
		}
		found = plugins[index].Setup != nil
		if err := plugin.ValidateSetup(&plugins[index]); err != nil {
			t.Fatalf("ValidateSetup = %v, want nil", err)
		}
	}
	if !found {
		t.Fatal("the plugin registers no setup")
	}
	i18ntest.Check(t, localeRoot{})
}

func TestSetupChecksTheBotToken(t *testing.T) {
	cases := map[string]struct {
		site    setupSite
		token   string
		state   plugin.SetupState
		message string
		err     error
	}{
		"accepted": {site: setupSite{status: http.StatusOK, answer: `{"ok":true,"result":{"id":7,"username":"herrscher_bot"}}`}, token: " 123:good ", state: plugin.SetupPassed, message: "telegram.setup.ok"},
		"refused":  {site: setupSite{status: http.StatusUnauthorized, answer: "{}"}, token: "123:bad", message: "telegram.setup.refused"},
		"unknown":  {site: setupSite{status: http.StatusNotFound, answer: "{}"}, token: "123:bad", message: "telegram.setup.refused"},
		"outage":   {site: setupSite{status: http.StatusBadGateway, answer: "{}"}, token: "123:good", err: plugin.ErrSetupStatus},
		"empty":    {token: " ", message: "telegram.setup.empty"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := checkSetupToken(t.Context(), plugin.SetupProbe{Values: map[string]string{tokenSetting: tc.token}, GetJSON: tc.site.getJSON})
			if got.State != tc.state || got.Message.Key != tc.message || !errors.Is(got.Err, tc.err) {
				t.Fatalf("check = %+v, want state %d, message %q, err %v", got, tc.state, tc.message, tc.err)
			}
			if tc.state == plugin.SetupPassed && (got.Message.Params["Name"] != "@herrscher_bot" || tc.site.url != "https://api.telegram.org/bot123:good/getMe") {
				t.Fatalf("asked %s, got %+v", tc.site.url, got)
			}
		})
	}
}

func TestASetupCheckThatCannotConnectNeverShowsTheToken(t *testing.T) {
	for _, token := range []string{"123:secret", "123:sec ret"} {
		escaped := url.PathEscape(token)
		for name, cause := range map[string]error{
			"in the address": errors.New("connection refused"),
			"in the cause":   errors.New("cannot reach /bot" + token + " nor /bot" + escaped),
		} {
			site := setupSite{err: &url.Error{Op: "Get", URL: "https://api.telegram.org/bot" + escaped + "/getMe", Err: cause}}
			got := checkSetupToken(t.Context(), plugin.SetupProbe{Values: map[string]string{tokenSetting: token}, GetJSON: site.getJSON})
			shown := fmt.Sprintf("%+v", got)
			if got.Err == nil || strings.Contains(shown, "api.telegram.org") || strings.Contains(shown, token) || strings.Contains(shown, escaped) {
				t.Fatalf("%s: check = %s", name, shown)
			}
		}
	}
}

func TestSetupFlagsWhatStopsTheGateway(t *testing.T) {
	const malformed, missing = "telegram.setup.malformed", "telegram.setup.user_missing"
	cases := []struct {
		settings map[string]string
		want     string
	}{
		{nil, missing},
		{map[string]string{ownerSetting: "@ana"}, malformed},
		{map[string]string{ownerSetting: "0"}, malformed},
		{map[string]string{usersSetting: "42, ana"}, malformed},
		{map[string]string{allowAllSetting: "maybe"}, malformed},
		{map[string]string{ownerSetting: "42", usersSetting: "42, ana"}, malformed},
		{map[string]string{ownerSetting: "@ana", allowAllSetting: "on"}, malformed},
		{map[string]string{ownerSetting: "42", allowAllSetting: "maybe"}, malformed},
		{map[string]string{ownerSetting: "42", chatsSetting: "mygroup"}, malformed},
		{map[string]string{allowAllSetting: "off"}, missing},
		{map[string]string{ownerSetting: "42"}, ""},
		{map[string]string{usersSetting: "42 43"}, ""},
		{map[string]string{allowAllSetting: "on"}, ""},
		{map[string]string{ownerSetting: "42", allowAllSetting: "off"}, ""},
		{map[string]string{ownerSetting: "42", chatsSetting: "-100500, -100600"}, ""},
	}
	for _, tc := range cases {
		got := ""
		if message := validateSetup(contracts.PluginConfig{Settings: tc.settings}); message != nil {
			got = message.Key
		}
		if got != tc.want {
			t.Errorf("settings %v: message %q, want %q", tc.settings, got, tc.want)
		}
	}
}
