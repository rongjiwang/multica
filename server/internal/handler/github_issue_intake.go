package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

const (
	githubReadyLabel       = "multica:ready"
	githubAgentLabelPrefix = "multica:agent/"
)

var errInvalidGitHubIssuePayload = errors.New("invalid github issue payload")

type ghIssueLabel struct {
	Name string `json:"name"`
}

type ghIssueActor struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Type  string `json:"type"`
}

type ghIssuePayload struct {
	Action string       `json:"action"`
	Label  ghIssueLabel `json:"label"`
	Issue  struct {
		ID        int64          `json:"id"`
		NodeID    string         `json:"node_id"`
		Number    int32          `json:"number"`
		Title     string         `json:"title"`
		Body      string         `json:"body"`
		State     string         `json:"state"`
		HTMLURL   string         `json:"html_url"`
		UpdatedAt time.Time      `json:"updated_at"`
		User      ghIssueActor   `json:"user"`
		Labels    []ghIssueLabel `json:"labels"`
		Assignees []ghIssueActor `json:"assignees"`
	} `json:"issue"`
	Repository struct {
		ID            int64  `json:"id"`
		Name          string `json:"name"`
		DefaultBranch string `json:"default_branch"`
		Owner         struct {
			Login string `json:"login"`
		} `json:"owner"`
	} `json:"repository"`
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	Sender ghIssueActor `json:"sender"`
}

type githubIssueRunSnapshot struct {
	SchemaVersion int    `json:"schema_version"`
	Source        string `json:"source"`
	GitHub        struct {
		InstallationID int64  `json:"installation_id"`
		RepositoryID   int64  `json:"repository_id"`
		Repository     string `json:"repository"`
		IssueNodeID    string `json:"issue_node_id"`
		IssueNumber    int32  `json:"issue_number"`
		URL            string `json:"url"`
		DefaultBranch  string `json:"default_branch"`
		DeliveryID     string `json:"delivery_id"`
	} `json:"github"`
	Authorization struct {
		PrincipalUserID string `json:"principal_user_id,omitempty"`
		SenderID        int64  `json:"sender_id"`
		SenderLogin     string `json:"sender_login"`
		SenderType      string `json:"sender_type"`
	} `json:"authorization"`
	Delegation struct {
		TriggerLabel   string `json:"trigger_label"`
		RequestedAgent string `json:"requested_agent,omitempty"`
	} `json:"delegation"`
	Issue json.RawMessage `json:"issue_snapshot"`
}

func requestedGitHubAgent(labels []ghIssueLabel) (string, error) {
	names := make(map[string]struct{})
	for _, label := range labels {
		if !strings.HasPrefix(label.Name, githubAgentLabelPrefix) {
			continue
		}
		name := strings.TrimSpace(strings.TrimPrefix(label.Name, githubAgentLabelPrefix))
		if name == "" {
			continue
		}
		names[name] = struct{}{}
	}
	if len(names) > 1 {
		return "", fmt.Errorf("multiple %s labels", githubAgentLabelPrefix)
	}
	for name := range names {
		return name, nil
	}
	return "", nil
}

func validateGitHubIssuePayload(p ghIssuePayload) error {
	if strings.TrimSpace(p.Action) == "" ||
		(p.Action == "labeled" && strings.TrimSpace(p.Label.Name) == "") ||
		p.Installation.ID == 0 || p.Repository.ID == 0 || p.Issue.ID == 0 ||
		p.Issue.Number <= 0 || p.Issue.NodeID == "" ||
		p.Repository.Owner.Login == "" || p.Repository.Name == "" ||
		p.Issue.Title == "" || p.Issue.HTMLURL == "" ||
		p.Issue.User.Login == "" || p.Issue.UpdatedAt.IsZero() ||
		p.Sender.ID == 0 || p.Sender.Login == "" {
		return errInvalidGitHubIssuePayload
	}
	if p.Issue.State != "open" && p.Issue.State != "closed" {
		return errInvalidGitHubIssuePayload
	}
	return nil
}

func (h *Handler) handleGitHubIssueEvent(ctx context.Context, deliveryID string, body []byte) error {
	var payload ghIssuePayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return fmt.Errorf("%w: %v", errInvalidGitHubIssuePayload, err)
	}
	if err := validateGitHubIssuePayload(payload); err != nil {
		return err
	}

	installation, err := h.Queries.GetGitHubInstallationByInstallationID(ctx, payload.Installation.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load github installation: %w", err)
	}
	if !installation.ConnectedByID.Valid {
		return fmt.Errorf("github installation has no authorizing principal")
	}

	tx, err := h.TxStarter.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin github issue intake: %w", err)
	}
	defer tx.Rollback(ctx)
	qtx := h.Queries.WithTx(tx)

	delivery, err := qtx.CreateGitHubWebhookDelivery(ctx, db.CreateGitHubWebhookDeliveryParams{
		WorkspaceID:    installation.WorkspaceID,
		InstallationID: payload.Installation.ID,
		DeliveryID:     deliveryID,
		EventType:      "issues",
		Action:         payload.Action,
		SenderID:       pgtype.Int8{Int64: payload.Sender.ID, Valid: true},
		SenderLogin:    payload.Sender.Login,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("claim github delivery: %w", err)
	}

	labelsJSON, err := json.Marshal(payload.Issue.Labels)
	if err != nil {
		return fmt.Errorf("marshal labels: %w", err)
	}
	assigneesJSON, err := json.Marshal(payload.Issue.Assignees)
	if err != nil {
		return fmt.Errorf("marshal assignees: %w", err)
	}
	workItem, err := qtx.UpsertGitHubWorkItem(ctx, db.UpsertGitHubWorkItemParams{
		WorkspaceID:     installation.WorkspaceID,
		InstallationID:  payload.Installation.ID,
		RepositoryID:    payload.Repository.ID,
		RepoOwner:       payload.Repository.Owner.Login,
		RepoName:        payload.Repository.Name,
		IssueNodeID:     payload.Issue.NodeID,
		IssueNumber:     payload.Issue.Number,
		Title:           payload.Issue.Title,
		Body:            payload.Issue.Body,
		State:           payload.Issue.State,
		HtmlUrl:         payload.Issue.HTMLURL,
		AuthorLogin:     payload.Issue.User.Login,
		Labels:          labelsJSON,
		Assignees:       assigneesJSON,
		SourceUpdatedAt: pgtype.Timestamptz{Time: payload.Issue.UpdatedAt, Valid: true},
		LastDeliveryID:  deliveryID,
	})
	stale := errors.Is(err, pgx.ErrNoRows)
	if stale {
		workItem, err = qtx.GetGitHubWorkItem(ctx, db.GetGitHubWorkItemParams{
			InstallationID: payload.Installation.ID,
			RepositoryID:   payload.Repository.ID,
			IssueNumber:    payload.Issue.Number,
		})
	}
	if err != nil {
		return fmt.Errorf("upsert github work item: %w", err)
	}

	outcome := "projected"
	var runID pgtype.UUID
	isReady := payload.Action == "labeled" && payload.Label.Name == githubReadyLabel
	if stale {
		outcome = "stale"
	} else if isReady {
		requestedAgent, agentErr := requestedGitHubAgent(payload.Issue.Labels)
		if agentErr != nil {
			outcome = "ambiguous_agent"
		} else {
			issueJSON, marshalErr := json.Marshal(payload.Issue)
			if marshalErr != nil {
				return fmt.Errorf("marshal issue snapshot: %w", marshalErr)
			}
			snapshot := githubIssueRunSnapshot{
				SchemaVersion: 1,
				Source:        "github_issue",
				Issue:         issueJSON,
			}
			snapshot.GitHub.InstallationID = payload.Installation.ID
			snapshot.GitHub.RepositoryID = payload.Repository.ID
			snapshot.GitHub.Repository = payload.Repository.Owner.Login + "/" + payload.Repository.Name
			snapshot.GitHub.IssueNodeID = payload.Issue.NodeID
			snapshot.GitHub.IssueNumber = payload.Issue.Number
			snapshot.GitHub.URL = payload.Issue.HTMLURL
			snapshot.GitHub.DefaultBranch = payload.Repository.DefaultBranch
			snapshot.GitHub.DeliveryID = deliveryID
			snapshot.Authorization.PrincipalUserID = uuidToString(installation.ConnectedByID)
			snapshot.Authorization.SenderID = payload.Sender.ID
			snapshot.Authorization.SenderLogin = payload.Sender.Login
			snapshot.Authorization.SenderType = payload.Sender.Type
			snapshot.Delegation.TriggerLabel = githubReadyLabel
			snapshot.Delegation.RequestedAgent = requestedAgent

			workPacket, marshalErr := json.Marshal(snapshot)
			if marshalErr != nil {
				return fmt.Errorf("marshal work packet: %w", marshalErr)
			}
			run, createErr := qtx.CreateQueuedGitHubRun(ctx, db.CreateQueuedGitHubRunParams{
				WorkspaceID:      installation.WorkspaceID,
				GithubWorkItemID: workItem.ID,
				PrincipalUserID:  installation.ConnectedByID,
				Title:            payload.Issue.Title,
				WorkPacket:       workPacket,
			})
			if errors.Is(createErr, pgx.ErrNoRows) {
				run, createErr = qtx.GetActiveGitHubRun(ctx, workItem.ID)
				outcome = "active_run"
			} else {
				outcome = "queued"
			}
			if createErr != nil {
				return fmt.Errorf("admit github run: %w", createErr)
			}
			runID = run.ID

			if outcome == "queued" {
				metadata, marshalErr := json.Marshal(map[string]any{
					"principal_user_id":   uuidToString(installation.ConnectedByID),
					"github_sender_id":    payload.Sender.ID,
					"github_sender_login": payload.Sender.Login,
					"requested_agent":     requestedAgent,
					"delivery_id":         deliveryID,
				})
				if marshalErr != nil {
					return fmt.Errorf("marshal queue event: %w", marshalErr)
				}
				if err := qtx.CreateGitHubQueuedRunEvent(ctx, db.CreateGitHubQueuedRunEventParams{
					RunID:    run.ID,
					Metadata: metadata,
				}); err != nil {
					return fmt.Errorf("create queue event: %w", err)
				}
			}
		}
	}

	_, err = qtx.MarkGitHubWebhookDeliveryProcessed(ctx, db.MarkGitHubWebhookDeliveryProcessedParams{
		ID:         delivery.ID,
		Outcome:    outcome,
		WorkItemID: workItem.ID,
		RunID:      runID,
	})
	if err != nil {
		return fmt.Errorf("finish github delivery: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit github issue intake: %w", err)
	}
	return nil
}
