package telegram

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	setupKeyPrefix = "telegram.setup."
	setupOrder     = 2
	redactedToken  = "[token]"
	unsetToken     = "unset"
)

func setupDeclaration() *contracts.SetupDeclaration {
	return &contracts.SetupDeclaration{
		Module: "github.com/Herrscherd/herrscher-telegram-gateway",
		About:  setupKeyPrefix + "about",
		Order:  setupOrder,
		Screen: &contracts.SetupScreen{
			Intro:    setupKeyPrefix + "intro",
			Validate: validateSetup,
			Modes: []contracts.SetupMode{{
				Fields: []contracts.SetupField{
					{Key: tokenSetting, Env: botVariable, Label: setupKeyPrefix + "token", Hint: setupKeyPrefix + "token_hint", Secret: true, Required: true},
					{Key: ownerSetting, Env: ownerVariable, Label: setupKeyPrefix + "user", Hint: setupKeyPrefix + "user_hint"},
				},
				Action: setupKeyPrefix + "probe",
				Check:  contracts.SetupCheck{Reads: []string{tokenSetting}, Background: true, Run: checkSetupToken},
			}},
		},
	}
}

func validateSetup(config contracts.PluginConfig) *contracts.SetupMessage {
	checked := contracts.PluginConfig{Settings: maps.Clone(config.Settings)}
	if checked.Settings == nil {
		checked.Settings = make(map[string]string)
	}
	checked.Settings[tokenSetting] = unsetToken
	_, err := parseSettings(checked)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errNoAudience):
		return &contracts.SetupMessage{Key: setupKeyPrefix + "user_missing"}
	}
	return &contracts.SetupMessage{Key: setupKeyPrefix + "malformed"}
}

func checkSetupToken(ctx context.Context, probe contracts.SetupProbe) contracts.SetupResult {
	token := strings.TrimSpace(probe.Values[tokenSetting])
	if token == "" {
		return contracts.SetupResult{Message: contracts.SetupMessage{Key: setupKeyPrefix + "empty"}}
	}
	var identity struct {
		Result struct {
			Username string `json:"username"`
		} `json:"result"`
	}
	status, err := probe.GetJSON(ctx, telegramAPIBase+"/bot"+token+"/getMe", http.Header{}, &identity)
	switch {
	case err != nil:
		return contracts.SetupResult{Err: withoutToken(err, token)}
	case status == http.StatusUnauthorized, status == http.StatusNotFound:
		return contracts.SetupResult{Message: contracts.SetupMessage{Key: setupKeyPrefix + "refused"}}
	case status != http.StatusOK:
		return contracts.SetupResult{Err: contracts.ErrSetupStatus}
	}
	return contracts.SetupResult{State: contracts.SetupPassed, Message: contracts.SetupMessage{Key: setupKeyPrefix + "ok", Params: map[string]any{"Name": "@" + identity.Result.Username}}}
}

type redactedError struct {
	text string
}

func (e redactedError) Error() string { return e.text }

func withoutToken(err error, token string) error {
	var request *url.Error
	if errors.As(err, &request) {
		err = request.Err
	}
	text := strings.ReplaceAll(err.Error(), token, redactedToken)
	return redactedError{text: strings.ReplaceAll(text, url.PathEscape(token), redactedToken)}
}
