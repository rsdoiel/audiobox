package audiobox

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
)

// mergeStatus is the HTTP status for an error from PlanMerge: an album that
// is not there is 404; a name that is ambiguous or a pair the tool refuses
// is 400, with the reasons in the message (audiobox/DS-0005).
func mergeStatus(err error) int {
	var refused *MergeRefusedError
	switch {
	case errors.Is(err, ErrNoSuchAlbum):
		return http.StatusNotFound
	case errors.Is(err, ErrAmbiguousAlbum), errors.As(err, &refused):
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

// readMergeBody reads {"keep": DIR, "drop": DIR}; on a problem it answers 400
// and returns ok false.
func readMergeBody(w http.ResponseWriter, r *http.Request) (keep, drop string, ok bool) {
	var body struct {
		Keep string `json:"keep"`
		Drop string `json:"drop"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || body.Keep == "" || body.Drop == "" {
		writeJSONError(w, http.StatusBadRequest, `body must be JSON with "keep" and "drop", the two album folders`)
		return "", "", false
	}
	return body.Keep, body.Drop, true
}

// handleMergePlan answers what merging DROP into KEEP would do, as
// `audiobox merge KEEP DROP` prints it. It changes nothing.
func (c *Collection) handleMergePlan(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		keep, drop, ok := readMergeBody(w, r)
		if !ok {
			return
		}
		plan, err := c.PlanMerge(keep, drop)
		if err != nil {
			code := mergeStatus(err)
			if code == http.StatusInternalServerError {
				logger.Printf("merge plan: %v", err)
			}
			writeJSONError(w, code, err.Error())
			return
		}
		writeJSON(w, plan)
	}
}

// handleMerge merges DROP into KEEP, as `audiobox merge KEEP DROP --yes`
// does: it makes the plan itself, never taking one from the client, then
// carries it out. A file that could not be done is put back and listed in the
// result's errors; the status is still 200, the client reads errors.
func (c *Collection) handleMerge(logger *log.Logger) http.HandlerFunc {
	var mu sync.Mutex // one merge at a time
	return func(w http.ResponseWriter, r *http.Request) {
		keep, drop, ok := readMergeBody(w, r)
		if !ok {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		plan, err := c.PlanMerge(keep, drop)
		if err != nil {
			code := mergeStatus(err)
			if code == http.StatusInternalServerError {
				logger.Printf("merge: %v", err)
			}
			writeJSONError(w, code, err.Error())
			return
		}
		res, err := c.ExecuteMerge(plan)
		if err != nil {
			logger.Printf("merge: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		logger.Printf("merge %s into %s: moved %d, held %d, repointed %d, blocked %d, errors %d",
			plan.Drop.Dir, plan.Keep.Dir, res.Moved, res.Held, res.Repointed, res.Blocked, len(res.Errors))
		writeJSON(w, res)
	}
}
