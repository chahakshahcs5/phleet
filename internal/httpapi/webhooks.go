package httpapi

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"phleet/internal/model"
	"phleet/internal/secrets"
)

type githubPush struct {
	Ref        string `json:"ref"`
	After      string `json:"after"`
	Deleted    bool   `json:"deleted"`
	Forced     bool   `json:"forced"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

type gitlabPush struct {
	ObjectKind string `json:"object_kind"`
	Ref        string `json:"ref"`
	After      string `json:"after"`
	Repository struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"repository"`
}

func (s *Server) webhookBase(r *http.Request) string {
	if publicURL, _ := s.Edge(); publicURL != "" {
		return strings.TrimRight(publicURL, "/")
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *Server) webhookURLs(r *http.Request, projectID string) (github, gitlab string) {
	base := s.webhookBase(r)
	return base + "/hooks/github/" + projectID, base + "/hooks/gitlab/" + projectID
}

func (s *Server) projectWebhookSecret(p model.Project) (string, error) {
	if p.WebhookSecretEnc == "" {
		return "", errors.New("webhook is not configured")
	}
	raw, err := secrets.Decrypt(s.cfg.SessionKey, p.WebhookSecretEnc)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (s *Server) handleGetProjectWebhook(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	github, gitlab := s.webhookURLs(r, p.ID)
	writeJSON(w, 200, map[string]any{
		"configured": p.WebhookSecretEnc != "",
		"githubUrl":  github,
		"gitlabUrl":  gitlab,
	})
}

func (s *Server) handleRotateProjectWebhook(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	if p.ParentID != "" {
		apiErr(w, 400, errors.New("webhooks are configured on the stack parent, not on a service"))
		return
	}
	if p.SourceType != "git" {
		apiErr(w, 400, errors.New("webhooks need a git source"))
		return
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		apiErr(w, 500, err)
		return
	}
	secret := hex.EncodeToString(buf)
	enc, err := secrets.Encrypt(s.cfg.SessionKey, []byte(secret))
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	p.WebhookSecretEnc = enc
	if err := s.st.UpdateProject(p); err != nil {
		apiErr(w, 500, err)
		return
	}
	_ = s.st.AddEvent("ui", "project.webhook", p.ID, "secret rotated")
	github, gitlab := s.webhookURLs(r, p.ID)
	writeJSON(w, 200, map[string]any{
		"configured": true, "secret": secret,
		"githubUrl": github, "gitlabUrl": gitlab,
	})
}

func (s *Server) handleGithubWebhook(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	secret, err := s.projectWebhookSecret(p)
	if err != nil {
		apiErr(w, 409, err)
		return
	}
	const maxWebhookBody = 1 << 20
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody+1))
	if err != nil {
		apiErr(w, 400, err)
		return
	}
	if len(body) > maxWebhookBody {
		apiErr(w, http.StatusRequestEntityTooLarge, errors.New("webhook payload exceeds 1 MB"))
		return
	}
	got := strings.TrimSpace(r.Header.Get("X-Hub-Signature-256"))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(got), []byte(want)) {
		apiErr(w, 401, errors.New("invalid webhook signature"))
		return
	}
	event := strings.TrimSpace(r.Header.Get("X-GitHub-Event"))
	if event == "pull_request" {
		_, _, _, previewsEnabled, _, _, _ := s.st.GetProjectExtra(p.ID)
		if !previewsEnabled {
			writeJSON(w, 202, map[string]any{"ok": true, "ignored": "previews disabled"})
			return
		}
		var pr struct {
			Action      string `json:"action"`
			Number      int    `json:"number"`
			PullRequest struct {
				Head struct {
					Ref string `json:"ref"`
					SHA string `json:"sha"`
				} `json:"head"`
			} `json:"pull_request"`
		}
		if err := json.Unmarshal(body, &pr); err != nil || pr.Number <= 0 {
			apiErr(w, 400, errors.New("invalid pull_request payload"))
			return
		}
		switch pr.Action {
		case "closed":
			s.deletePreviewByPR(p, pr.Number)
			writeJSON(w, 202, map[string]any{"ok": true, "preview": "deleted"})
		case "opened", "synchronize", "reopened":
			pv, err := s.upsertPreview(p, pr.Number, pr.PullRequest.Head.Ref, pr.PullRequest.Head.SHA, 72*time.Hour)
			if err != nil {
				apiErr(w, 409, err)
				return
			}
			writeJSON(w, 202, map[string]any{"ok": true, "preview": pv})
		default:
			writeJSON(w, 202, map[string]any{"ok": true, "ignored": "pr action " + pr.Action})
		}
		return
	}
	if event != "" && event != "push" {
		writeJSON(w, 202, map[string]any{"ok": true, "ignored": "not a push event"})
		return
	}
	var payload githubPush
	if err := json.Unmarshal(body, &payload); err != nil {
		apiErr(w, 400, err)
		return
	}
	if payload.Deleted || payload.After == "" || strings.Trim(payload.After, "0") == "" {
		writeJSON(w, 202, map[string]any{"ok": true, "ignored": "branch deleted"})
		return
	}
	if !webhookRefMatches(p, payload.Ref) {
		writeJSON(w, 202, map[string]any{"ok": true, "ignored": "branch does not match"})
		return
	}
	n, err := s.deployAtRef(p, payload.After)
	if err != nil {
		apiErr(w, 409, err)
		return
	}
	_ = s.st.AddEvent("webhook", "deploy.start", p.ID, fmt.Sprintf("github %s (%s)", payload.After, payload.Repository.FullName))
	writeJSON(w, 202, map[string]any{"ok": true, "deployments": n})
}

func (s *Server) handleGitlabWebhook(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	secret, err := s.projectWebhookSecret(p)
	if err != nil {
		apiErr(w, 409, err)
		return
	}
	if !secureEq(strings.TrimSpace(r.Header.Get("X-Gitlab-Token")), secret) {
		apiErr(w, 401, errors.New("invalid webhook token"))
		return
	}
	if event := strings.TrimSpace(r.Header.Get("X-Gitlab-Event")); event != "" && !strings.EqualFold(event, "push hook") {
		writeJSON(w, 202, map[string]any{"ok": true, "ignored": "not a push event"})
		return
	}
	const maxWebhookBody = 1 << 20
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody+1))
	if err != nil {
		apiErr(w, 400, err)
		return
	}
	if len(body) > maxWebhookBody {
		apiErr(w, http.StatusRequestEntityTooLarge, errors.New("webhook payload exceeds 1 MB"))
		return
	}
	var payload gitlabPush
	if err := json.Unmarshal(body, &payload); err != nil {
		apiErr(w, 400, err)
		return
	}
	if payload.ObjectKind != "" && payload.ObjectKind != "push" {
		writeJSON(w, 202, map[string]any{"ok": true, "ignored": "not a push event"})
		return
	}
	if payload.After == "" || strings.Trim(payload.After, "0") == "" {
		writeJSON(w, 202, map[string]any{"ok": true, "ignored": "branch deleted"})
		return
	}
	if !webhookRefMatches(p, payload.Ref) {
		writeJSON(w, 202, map[string]any{"ok": true, "ignored": "branch does not match"})
		return
	}
	n, err := s.deployAtRef(p, payload.After)
	if err != nil {
		apiErr(w, 409, err)
		return
	}
	_ = s.st.AddEvent("webhook", "deploy.start", p.ID, fmt.Sprintf("gitlab %s (%s)", payload.After, payload.Repository.Name))
	writeJSON(w, 202, map[string]any{"ok": true, "deployments": n})
}

func webhookRefMatches(p model.Project, ref string) bool {
	branch := strings.TrimSpace(p.Branch)
	if branch == "" {
		branch = "main"
	}
	return ref == "refs/heads/"+branch
}

// deployAtRef triggers one deployment per online replica. A stack deploys all
// of its child services at the same commit.
func (s *Server) deployAtRef(p model.Project, ref string) (int, error) {
	s.deployMu.Lock()
	defer s.deployMu.Unlock()
	targets := []model.Project{p}
	if p.Kind == "stack" {
		children, err := s.st.ListChildProjects(p.ID)
		if err != nil {
			return 0, err
		}
		if len(children) == 0 {
			return 0, errors.New("this stack has no services")
		}
		targets = children
	}
	total := 0
	for _, target := range targets {
		if target.SourceType != "git" {
			return total, fmt.Errorf("%s needs a git source for webhook deploys", target.Name)
		}
		if !projectDeployable(target) {
			return total, fmt.Errorf("%s has no deployable source", target.Name)
		}
		if !s.releaseQueuedDeployments(target.ID) {
			return total, fmt.Errorf("%s already has a deployment in progress", target.Name)
		}
		placements, err := s.ensurePlacements(target)
		if err != nil {
			return total, err
		}
		if placementsStopped(placements) {
			return total, fmt.Errorf("%s is stopped; start it before deploying", target.Name)
		}
		deployed := 0
		for _, pl := range placements {
			if pl.Desired == "stopped" {
				continue
			}
			if !s.hub.Online(pl.ServerID) {
				// Queue the push for when the phone reconnects.
				if _, err := s.queueDeployment(target, pl, ref); err != nil {
					return total, fmt.Errorf("%s: %w", target.Name, err)
				}
				deployed++
				continue
			}
			if _, err := s.startDeployment(target, pl, ref); err != nil {
				if !s.hub.Online(pl.ServerID) {
					if _, qerr := s.queueDeployment(target, pl, ref); qerr != nil {
						return total, fmt.Errorf("%s: %w", target.Name, qerr)
					}
					deployed++
					continue
				}
				return total, fmt.Errorf("%s: %w", target.Name, err)
			}
			deployed++
		}
		if deployed == 0 {
			return total, fmt.Errorf("%s has no eligible replica", target.Name)
		}
		total += deployed
	}
	return total, nil
}
