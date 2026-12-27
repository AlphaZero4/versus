package store

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"versus/internal/model"
)

const (
	startingPoints = 1000
	maxStake       = 100
	maxUserIDLen   = 64
)

func validUserID(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", errorf(http.StatusBadRequest, "userId is required")
	}
	if len(id) > maxUserIDLen {
		return "", errorf(http.StatusBadRequest, "userId must be at most %d characters", maxUserIDLen)
	}
	return id, nil
}

// ensureUser returns the user, creating it with the starting balance. Caller
// holds the write lock.
func (s *Store) ensureUser(id string) *model.User {
	if u, ok := s.users[id]; ok {
		return u
	}
	r := []rune(id)
	if len(r) > 4 {
		r = r[len(r)-4:]
	}
	u := &model.User{ID: id, DisplayName: "Guest " + string(r), Points: startingPoints}
	s.users[id] = u
	return u
}

// userCopy returns a copy of u. Accuracy is the share of their votes on settled
// questions that were right. Odds alone cannot tell: a vote raises its own odds.
func (s *Store) userCopy(u *model.User) model.User {
	c := *u
	settled, right := 0, 0
	for _, v := range s.userVotes[u.ID] {
		if m := s.markets[v.MarketID].m; m.Status == "resolved" {
			settled++
			if m.ResolvedOutcomeID == v.OutcomeID {
				right++
			}
		}
	}
	if settled > 0 {
		c.Accuracy = round(float64(right)/float64(settled), 3)
	}
	return c
}

// GetOrCreateUser returns a user, creating it with 1000 points if unknown.
func (s *Store) GetOrCreateUser(id string) (model.User, error) {
	id, err := validUserID(id)
	if err != nil {
		return model.User{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.userCopy(s.ensureUser(id)), nil
}

// Vote stakes a user's points on an outcome and moves the odds.
func (s *Store) Vote(marketID string, req model.VoteRequest) (model.VoteResponse, error) {
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	ms, ok := s.markets[marketID]
	if !ok {
		return model.VoteResponse{}, notFound(marketID)
	}
	ms.closeIfEnded(now)
	if ms.m.Status != "open" {
		return model.VoteResponse{}, errorf(http.StatusConflict, "market is %s", ms.m.Status)
	}
	idx := outcomeIndex(ms.m, req.OutcomeID)
	if idx < 0 {
		return model.VoteResponse{}, errorf(http.StatusBadRequest, "unknown outcome %q", req.OutcomeID)
	}
	uid, err := validUserID(req.UserID)
	if err != nil {
		return model.VoteResponse{}, err
	}
	u := s.ensureUser(uid)
	limit := min(maxStake, u.Points)
	if limit < 1 {
		return model.VoteResponse{}, errorf(http.StatusBadRequest, "not enough points to vote")
	}
	if req.Stake < 1 || req.Stake > limit {
		return model.VoteResponse{}, errorf(http.StatusBadRequest, "stake must be between 1 and %d", limit)
	}

	v := model.Vote{
		ID:                fmt.Sprintf("v-%d-%d", now.UnixMilli(), s.voteSeq+1),
		MarketID:          marketID,
		OutcomeID:         req.OutcomeID,
		UserID:            uid,
		Stake:             req.Stake,
		ProbabilityAtVote: ms.m.Outcomes[idx].Probability,
		CreatedAt:         now,
	}
	if err := s.saveVote(v); err != nil {
		return model.VoteResponse{}, errorf(http.StatusInternalServerError, "vote not counted, it could not be saved: %v", err)
	}
	s.count(ms, idx, v)
	return model.VoteResponse{Market: copyMarket(ms.m), Vote: v, User: s.userCopy(u)}, nil
}

// count applies a vote to the odds, the user's points and their list of votes.
func (s *Store) count(ms *marketState, idx int, v model.Vote) {
	ms.applyVote(idx, v.Stake, v.CreatedAt)
	u := s.ensureUser(v.UserID)
	u.Points -= v.Stake
	u.VotesCount++
	s.voteSeq++
	s.userVotes[v.UserID] = append(s.userVotes[v.UserID], v)
}

// UserVotes returns a user's votes enriched with their markets, newest first.
func (s *Store) UserVotes(id string) []model.VoteWithMarket {
	s.mu.RLock()
	defer s.mu.RUnlock()
	votes := s.userVotes[strings.TrimSpace(id)]
	out := make([]model.VoteWithMarket, 0, len(votes))
	for i := len(votes) - 1; i >= 0; i-- {
		v := votes[i]
		vm := model.VoteWithMarket{Vote: v, Market: copyMarket(model.Market{})}
		if ms, ok := s.markets[v.MarketID]; ok {
			vm.Market = copyMarket(ms.m)
			if j := outcomeIndex(ms.m, v.OutcomeID); j >= 0 {
				vm.OutcomeLabel = ms.m.Outcomes[j].Label
				vm.CurrentProbability = ms.m.Outcomes[j].Probability
			}
		}
		out = append(out, vm)
	}
	return out
}

// Leaderboard returns the top 20 users by points.
func (s *Store) Leaderboard() []model.User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.User, 0, len(s.users))
	for _, u := range s.users {
		out = append(out, s.userCopy(u))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Points != out[j].Points {
			return out[i].Points > out[j].Points
		}
		if out[i].VotesCount != out[j].VotesCount {
			return out[i].VotesCount > out[j].VotesCount
		}
		return out[i].DisplayName < out[j].DisplayName
	})
	if len(out) > 20 {
		out = out[:20]
	}
	return out
}
