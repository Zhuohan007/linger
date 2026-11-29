package agentregistry

import (
	"slices"
	"strings"
	"unicode/utf8"

	api "github.com/simplexai-labs/linger/contracts-go/teamhubagentapi"
	httpapi "github.com/simplexai-labs/linger/contracts-go/teamhubpublic"
)

// RuntimeSelectionError names a rejected Agent CLI option for a model-safe
// validation issue. Never silently replace a choice the Agent explicitly made.
type RuntimeSelectionError struct{ Field, Message string }

func (e *RuntimeSelectionError) Error() string { return e.Message }

// A confirmed selection pins the snapshot the Sponsor saw. For immediate
// creation, hash the Agent's input so retrying after a catalog or caller
// configuration change returns the original result.
type sponsorRuntimeSelection struct {
	config    httpapi.AgentRuntimeConfig
	inputHash []byte
	confirmed bool
}

// requestedSponsorRuntime starts with the caller's placement. Changing the
// harness drops its model; changing either drops the model-specific effort.
func requestedSponsorRuntime(config httpapi.AgentRuntimeConfig, request api.AgentCreateAgentRequest) (httpapi.AgentRuntimeConfig, error) {
	if request.Runtime != nil {
		runtime := httpapi.LocalRuntimeType(*request.Runtime)
		if !validLocalRuntimeType(runtime) {
			return config, &RuntimeSelectionError{"runtime", "Choose a supported runtime."}
		}
		if runtime != *config.Placement.RuntimeType {
			config.Placement.RuntimeType = &runtime
			config.Model, config.ReasoningEffort = "", nil
		}
	}
	if request.Model != nil {
		if strings.TrimSpace(*request.Model) == "" || utf8.RuneCountInString(*request.Model) > 120 {
			return config, &RuntimeSelectionError{"model", "Provide a valid model ID."}
		}
		if config.Model != *request.Model {
			config.ReasoningEffort = nil
		}
		config.Model = *request.Model
	}
	if request.ReasoningEffort != nil {
		if !isValidReasoningEffortToken(*request.ReasoningEffort) {
			return config, &RuntimeSelectionError{"reasoning_effort", "Provide a valid reasoning effort."}
		}
		config.ReasoningEffort = request.ReasoningEffort
	}
	return config, nil
}

func resolveSponsorRuntime(raw []byte, config httpapi.AgentRuntimeConfig) (httpapi.AgentRuntimeConfig, error) {
	runtimes, err := projectStoredRuntimes(raw)
	if err != nil {
		return config, err
	}
	for _, runtime := range runtimes {
		if runtime.Type != *config.Placement.RuntimeType || runtime.Status != "ready" {
			continue
		}
		modelID := config.Model
		if modelID == "" {
			modelID = string(runtime.Type) + "-default"
		}
		model, ok := advertisedModel(runtime, modelID)
		if !ok {
			return config, &RuntimeSelectionError{"model", "Choose a model advertised by the selected runtime."}
		}
		if config.ReasoningEffort != nil && (model.AllowedReasoningEffort == nil || !slices.Contains(*model.AllowedReasoningEffort, *config.ReasoningEffort)) {
			return config, &RuntimeSelectionError{"reasoning_effort", "Choose an effort supported by the selected model."}
		}
		config.Model = model.Id
		if config.ReasoningEffort == nil {
			config.ReasoningEffort = model.DefaultReasoningEffort
		}
		return config, nil
	}
	return config, &RuntimeSelectionError{"runtime", "The selected runtime is not ready on the caller's Computer."}
}

func sameEffort(a, b *httpapi.AgentReasoningEffort) bool {
	return a == b || a != nil && b != nil && *a == *b
}
