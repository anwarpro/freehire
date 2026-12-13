package facebookfeed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/strelov1/freehire/internal/platform/db"
)

var (
	ErrIntakeInvalid   = errors.New("invalid social intake request")
	ErrIntakeForbidden = errors.New("source is not authorized for public external intake")
	ErrIntakeConflict  = errors.New("client_batch_id was already used for different content")
	ErrIntakeLimit     = errors.New("daily intake limit reached")
)

type IntakePost struct {
	SourceID   int64      `json:"source_id"`
	PostID     string     `json:"post_id"`
	URL        string     `json:"url"`
	RawText    string     `json:"raw_text"`
	PostedAt   *time.Time `json:"posted_at"`
	ObservedAt time.Time  `json:"observed_at"`
	Visibility string     `json:"visibility"`
}
type IntakeBatch struct {
	SchemaVersion int          `json:"schema_version"`
	ClientBatchID string       `json:"client_batch_id"`
	Posts         []IntakePost `json:"posts"`
}
type IntakeReceipt struct {
	ID               string                        `json:"id"`
	ClientBatchID    string                        `json:"client_batch_id"`
	Status           string                        `json:"status"`
	CoverageComplete bool                          `json:"coverage_complete"`
	Items            []db.ListSocialIngestItemsRow `json:"items"`
}

type Intake struct {
	Pool    *pgxpool.Pool
	Queries *db.Queries
}

var batchName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{0,99}$`)

func (b *IntakeBatch) Validate(now time.Time) error {
	if b.SchemaVersion != 1 || !batchName.MatchString(b.ClientBatchID) || len(b.Posts) < 1 || len(b.Posts) > 20 {
		return fmt.Errorf("%w: schema_version=1, stable client_batch_id and 1-20 posts required", ErrIntakeInvalid)
	}
	for i := range b.Posts {
		p := &b.Posts[i]
		_, id, canonical, err := postIdentity(p.URL)
		if err != nil || id != p.PostID || p.SourceID <= 0 || p.Visibility != "public" {
			return fmt.Errorf("%w: post %d requires matching Facebook group permalink/post_id and public visibility", ErrIntakeInvalid, i)
		}
		if len(p.RawText) > 20000 || !utf8.ValidString(p.RawText) || strings.ContainsRune(p.RawText, 0) || p.ObservedAt.IsZero() || p.ObservedAt.After(now.Add(5*time.Minute)) || p.ObservedAt.Before(now.Add(-7*24*time.Hour)) {
			return fmt.Errorf("%w: post %d has invalid text or observed_at (within last 7 days)", ErrIntakeInvalid, i)
		}
		if p.PostedAt != nil && (p.PostedAt.After(now.Add(5*time.Minute)) || p.PostedAt.Before(time.Date(2004, 1, 1, 0, 0, 0, 0, time.UTC))) {
			return fmt.Errorf("%w: invalid posted_at", ErrIntakeInvalid)
		}
		p.URL = canonical
	}
	return nil
}

func digest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Submit serializes each key's budget and idempotency decision in one transaction.
// All source authorization and validation precedes any receipt or raw-content write.
func (s Intake) Submit(ctx context.Context, keyID int64, b IntakeBatch) (IntakeReceipt, error) {
	if err := b.Validate(time.Now()); err != nil {
		return IntakeReceipt{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return IntakeReceipt{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.Queries.WithTx(tx)
	key, err := q.LockSocialIngestKey(ctx, keyID)
	if err != nil {
		return IntakeReceipt{}, err
	}
	hash := digest(b)
	prior, err := q.GetSocialIngestBatchByClient(ctx, db.GetSocialIngestBatchByClientParams{KeyID: keyID, ClientBatchID: b.ClientBatchID})
	if err == nil {
		if prior.PayloadHash != hash {
			return IntakeReceipt{}, ErrIntakeConflict
		}
		if err = tx.Commit(ctx); err != nil {
			return IntakeReceipt{}, err
		}
		return s.Receipt(ctx, keyID, prior.ID)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return IntakeReceipt{}, err
	}
	sources, err := q.SocialIngestSources(ctx, key.SourceIds)
	if err != nil {
		return IntakeReceipt{}, err
	}
	allowed := map[int64]string{}
	for _, source := range sources {
		if source.Enabled && source.CollectionMethod == "external" {
			allowed[source.ID] = source.URL
		}
	}
	for _, p := range b.Posts {
		group, _, _, _ := postIdentity(p.URL)
		if allowed[p.SourceID] != "https://www.facebook.com/groups/"+group+"/" {
			return IntakeReceipt{}, ErrIntakeForbidden
		}
	}
	count, err := q.SocialIngestDailyCount(ctx, keyID)
	if err != nil {
		return IntakeReceipt{}, err
	}
	if int64(count)+int64(len(b.Posts)) > key.DailyLimit {
		return IntakeReceipt{}, ErrIntakeLimit
	}
	id := uuid.NewString()
	if err = q.CreateSocialIngestBatch(ctx, db.CreateSocialIngestBatchParams{ID: id, KeyID: keyID, ClientBatchID: b.ClientBatchID, PayloadHash: hash, ItemCount: int64(len(b.Posts))}); err != nil {
		return IntakeReceipt{}, err
	}
	for i, p := range b.Posts {
		posted := pgtype.Timestamptz{}
		if p.PostedAt != nil {
			posted = pgtype.Timestamptz{Time: *p.PostedAt, Valid: true}
		}
		in := db.CreateSocialIngestItemParams{ID: uuid.NewString(), BatchID: id, ItemIndex: int64(i), SourceID: p.SourceID, PostID: p.PostID, URL: p.URL, RawText: p.RawText, PostedAt: posted, ObservedAt: pgtype.Timestamptz{Time: p.ObservedAt, Valid: true}, ContentHash: digest(struct {
			Text     string
			PostedAt *time.Time
		}{p.RawText, p.PostedAt}), Status: "queued"}
		inserted, e := q.CreateSocialIngestItem(ctx, in)
		if e != nil {
			return IntakeReceipt{}, e
		}
		if inserted == 0 {
			original, e := q.FindSocialIngestOriginal(ctx, db.FindSocialIngestOriginalParams{SourceID: p.SourceID, PostID: p.PostID, ContentHash: in.ContentHash})
			if e != nil {
				return IntakeReceipt{}, e
			}
			in.Status = "duplicate"
			in.DuplicateOf = original
			if _, e = q.CreateSocialIngestItem(ctx, in); e != nil {
				return IntakeReceipt{}, e
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return IntakeReceipt{}, err
	}
	return s.Receipt(ctx, keyID, id)
}

func (s Intake) Receipt(ctx context.Context, keyID int64, id string) (IntakeReceipt, error) {
	b, err := s.Queries.GetSocialIngestBatch(ctx, db.GetSocialIngestBatchParams{ID: id, KeyID: keyID})
	if err != nil {
		return IntakeReceipt{}, err
	}
	items, err := s.Queries.ListSocialIngestItems(ctx, id)
	if err != nil {
		return IntakeReceipt{}, err
	}
	r := IntakeReceipt{ID: id, ClientBatchID: b.ClientBatchID, Status: "complete", Items: items}
	for _, item := range items {
		if item.Status == "queued" || item.Status == "processing" {
			r.Status = "pending"
			break
		}
		if item.Status == "failed" || item.Status == "needs_review" || item.Status == "rejected" {
			r.Status = "attention"
		}
	}
	return r, nil
}
