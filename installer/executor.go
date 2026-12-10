package installer

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Driver interface {
	Observe(context.Context, Resource, Receipt) (Observation, error)
	Apply(context.Context, Resource, Operation, Receipt) (Observation, error)
	Remove(context.Context, Resource, Receipt) (Observation, error)
}

type SelectionDriver interface {
	ForSelection([]string, State) (Driver, error)
}

func driverForSelection(c *Catalog, target Context, state State, request Request, driver Driver) (Driver, error) {
	bound, ok := driver.(SelectionDriver)
	if !ok || request.Mode == "restore" || request.Mode == "abandon" {
		return driver, nil
	}
	effective, err := effectiveRequest(state, request)
	if err != nil {
		return nil, err
	}
	wanted, err := c.Closure(append(append([]string{}, effective.Selected...), effective.Keep...), target)
	if err != nil {
		return nil, err
	}
	return bound.ForSelection(wanted, state)
}

func mutating(action string) bool {
	return action == "install" || action == "repair" || action == "update" || action == "remove" || action == "adopt"
}

type InventoryDriver interface {
	ObserveInventory(context.Context, *Catalog, Context, State) (map[string]Observation, error)
	VerifyInventory(context.Context, *Catalog, Context, State, Plan) error
}

type MutationGuard interface {
	AcquireMutation(context.Context) (func() error, error)
}

type TransactionDriver interface {
	FinishTransaction(context.Context, Plan, map[string]Receipt) (map[string][]string, error)
}

type Result struct {
	Status  string `json:"status"`
	Plan    Plan   `json:"plan"`
	Message string `json:"message,omitempty"`
	Log     string `json:"log,omitempty"`
}

var ErrPlanChanged = errors.New("machine or selection changed; review a fresh plan before applying")

func Observe(ctx context.Context, c *Catalog, target Context, state State, request Request, driver Driver) (map[string]Observation, error) {
	driver, err := driverForSelection(c, target, state, request, driver)
	if err != nil {
		return nil, err
	}
	return observeSelection(ctx, c, target, state, request, driver)
}

func observeSelection(ctx context.Context, c *Catalog, target Context, state State, request Request, driver Driver) (map[string]Observation, error) {
	request, err := effectiveRequest(state, request)
	if err != nil {
		return nil, err
	}
	if request.Mode == "abandon" {
		return map[string]Observation{}, nil
	}
	if request.Mode == "restore" {
		provider, ok := driver.(ResourceRestoreDriver)
		if !ok || state.Transaction.InFlight == "" {
			return nil, errors.New("this interrupted provider has no file restoration action")
		}
		id := state.Transaction.InFlight
		o, err := provider.ObserveRestore(ctx, id, state.Receipts[id])
		return map[string]Observation{id: o}, err
	}
	return observeResources(ctx, c, target, state, request, driver)
}

func observeResources(ctx context.Context, c *Catalog, target Context, state State, request Request, driver Driver) (map[string]Observation, error) {
	roots := append(append([]string{}, request.Selected...), request.Keep...)
	for id := range state.Receipts {
		roots = append(roots, id)
	}
	inventory := map[string]Observation{}
	if provider, ok := driver.(InventoryDriver); ok {
		var err error
		inventory, err = provider.ObserveInventory(ctx, c, target, state)
		if err != nil {
			return nil, fmt.Errorf("inspect complete provider inventory: %w", err)
		}
		for id, o := range inventory {
			r, exists := c.Resource(id)
			if !exists || r.Action == "" || !r.Available(target) || !operationID.MatchString(o.Inventory) {
				return nil, fmt.Errorf("invalid or unmapped provider member %q", id)
			}
			if o.Present {
				roots = append(roots, id)
			}
		}
	}
	ids, err := c.Closure(roots, target)
	if err != nil {
		return nil, err
	}
	observed := maps.Clone(inventory)
	for _, id := range ids {
		r, _ := c.Resource(id)
		if r.Action == "" {
			continue
		}
		o, inventoried := inventory[id]
		if !inventoried {
			o, err = driver.Observe(ctx, r, state.Receipts[r.ID])
			if err != nil {
				return nil, fmt.Errorf("inspect %s: %w", r.Name, err)
			}
		}
		if o.Present && (o.Fingerprint == "" || o.Identity == "" || o.Provider == "") {
			return nil, fmt.Errorf("%s probe returned incomplete ownership evidence", r.Name)
		}
		o.Consumers = sortedUnique(o.Consumers)
		observed[id] = o
	}
	return observed, nil
}

func Execute(ctx context.Context, c *Catalog, target Context, source, home, statePath string, request Request, driver Driver) (result Result, resultErr error) {
	result = Result{Status: "failed"}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if request.ExpectedPlan == "" {
		return result, errors.New("apply requires the exact reviewed plan identity")
	}
	if request.Mode == "plan" || request.Mode == "check" {
		return result, errors.New("read-only request cannot apply changes")
	}
	unlock, err := Lock(filepath.Dir(statePath))
	if err != nil {
		return result, err
	}
	defer func() {
		resultErr = errors.Join(resultErr, unlock())
		if resultErr != nil {
			result.Status = "failed"
		}
	}()
	if provider, ok := driver.(MutationGuard); ok {
		release, err := provider.AcquireMutation(ctx)
		if err != nil {
			return result, err
		}
		defer func() {
			resultErr = errors.Join(resultErr, release())
			if resultErr != nil {
				result.Status = "failed"
			}
		}()
	}
	state, err := LoadState(statePath, home)
	if err != nil {
		return result, err
	}
	logNotes := []string{}
	log, err := openApplyLog(filepath.Dir(statePath), time.Now())
	if err != nil {
		logNotes = append(logNotes, "Apply log issue: "+err.Error())
	}
	if log != nil {
		ctx = log.attach(ctx)
	}
	defer func() {
		if log != nil {
			result.Log = log.file.Name()
			if err := log.close(); err != nil {
				logNotes = append(logNotes, "Apply log is incomplete: "+err.Error())
			}
		}
		if len(logNotes) != 0 {
			result.Message = strings.TrimSpace(result.Message + "\n" + strings.Join(logNotes, "\n"))
		}
	}()
	journalStarted := false
	defer func() {
		if resultErr != nil && journalStarted && state.Transaction != nil {
			state.Transaction.Error = resultErr.Error()
			resultErr = errors.Join(resultErr, SaveState(statePath, state))
		}
	}()
	driver, err = driverForSelection(c, target, state, request, driver)
	if err != nil {
		return result, err
	}
	reportStep(ctx, "Checking the system against the approved plan")
	observed, err := observeSelection(ctx, c, target, state, request, driver)
	if err != nil {
		return result, err
	}
	plan, err := PlanChanges(c, target, state, request, observed, source)
	if err != nil {
		return result, err
	}
	result.Plan = plan
	if plan.ID != request.ExpectedPlan {
		return result, ErrPlanChanged
	}
	if provider, ok := driver.(ElevationDriver); ok {
		release, err := provider.Elevate(ctx, plan)
		if err != nil {
			return result, err
		}
		defer func() {
			resultErr = errors.Join(resultErr, release())
			if resultErr != nil {
				result.Status = "failed"
			}
		}()
	}
	if plan.ResourceResume != nil {
		journalStarted = true
		if plan.Mode == "restore" {
			return executeResourceRestore(ctx, statePath, &state, plan, driver)
		}
		return executeResourceResume(ctx, c, statePath, &state, plan, driver)
	}
	state.Schema, state.Context, state.Target, state.Source = 1, target, home, source
	if state.Receipts == nil {
		state.Receipts = map[string]Receipt{}
	}
	if state.Transaction != nil {
		archive, err := archiveTransaction(filepath.Dir(statePath), *state.Transaction)
		if err != nil {
			return result, err
		}
		state.PastTransactions = sortedUnique(append(state.PastTransactions, archive))
	}
	if request.Mode == "abandon" {
		preserved, err := finalizeTransaction(ctx, driver, plan, &state)
		if err != nil {
			return result, err
		}
		for id, receipt := range state.Receipts {
			if receipt.Status == "in-progress" {
				receipt.Status, receipt.Reason = "needs-action", "interrupted operation abandoned; inspect preserved resources before taking ownership"
				state.Receipts[id] = receipt
			}
		}
		state.Transaction = nil
		state.Generation++
		if err := SaveState(statePath, state); err != nil {
			return result, err
		}
		result.Status, result.Message = "ready", "transaction archived; resources and ownership receipts preserved"
		for _, path := range preserved {
			result.Message += "\nPreserved file: " + path
		}
		return result, nil
	}
	state.Transaction = &Transaction{Plan: plan}
	if err := SaveState(statePath, state); err != nil {
		return result, err
	}
	journalStarted = true
	pending := false
	blocked := map[string]string{}
	removed := map[string]Receipt{}
	total, step := 0, 0
	for _, op := range plan.Operations {
		if mutating(op.Action) {
			total++
		}
	}
	for index := 0; index < len(plan.Operations); index++ {
		op := plan.Operations[index]
		if err := ctx.Err(); err != nil {
			return result, err
		}
		r, _ := c.Resource(op.Resource)
		if op.Action == "install" || op.Action == "repair" || op.Action == "update" || op.Action == "adopt" || op.Action == "keep" {
			dependencies, err := c.Closure(r.Dependencies(target), target)
			if err != nil {
				return result, err
			}
			for _, id := range dependencies {
				if reason, waiting := blocked[id]; waiting {
					op.Action, op.Reason = "pending", "waiting for "+id+": "+reason
					break
				}
			}
		}
		receipt, exists := state.Receipts[r.ID]
		if request.Retry {
			receipt = recoverCompletion(receipt, op.Observed)
		}
		if !exists {
			receipt = Receipt{Ownership: "reused", Before: op.Observed, After: op.Observed, Status: "ready"}
		}
		switch op.Action {
		case "retain", "keep":
			if receipt.Status == "removed" {
				state.Receipts[r.ID] = receipt
				break
			}
			receipt.Status, receipt.Reason = "retained", op.Reason
			if op.Action == "keep" {
				receipt.Status = "ready"
			}
			state.Receipts[r.ID] = receipt
		case "pending":
			if mutating(plan.Operations[index].Action) {
				step++
				reportStep(ctx, "[%d/%d] %s needs action: %s", step, total, r.Name, op.Reason)
			}
			pending = true
			blocked[r.ID] = op.Reason
			if receipt.Status == "removed" {
				state.Receipts[r.ID] = receipt
				break
			}
			receipt.Status, receipt.Reason = "needs-action", op.Reason
			if exists || op.Observed.Present {
				state.Receipts[r.ID] = receipt
			}
		case "forget":
			if completedBaselineRemoval(receipt, op.Observed) {
				removed[r.ID] = receipt
			}
			state.Receipts[r.ID] = removedReceipt(receipt, op.Observed)
		case "install", "repair", "update", "adopt", "remove":
			step++
			started := time.Now()
			reportStep(ctx, "[%d/%d] %s%s", step, total, progressVerb(r, op.Action), r.Name)
			if provider, ok := driver.(InventoryDriver); ok {
				if err := provider.VerifyInventory(ctx, c, target, state, plan); err != nil {
					return result, fmt.Errorf("provider inventory changed before %s: %w", r.Name, err)
				}
			}
			fresh, err := driver.Observe(ctx, r, receipt)
			if err != nil {
				return result, err
			}
			fresh.Consumers = sortedUnique(fresh.Consumers)
			introduced := introducedByEarlierOperation(plan, state, index, op, fresh)
			if !sameArtifact(op.Observed, fresh) && !introduced || !slices.Equal(op.Observed.Consumers, fresh.Consumers) || op.Action != "remove" && op.Observed.Desired != fresh.Desired {
				return result, fmt.Errorf("%s changed after approval; review a new plan", r.Name)
			}
			if op.Action != "remove" && fresh.Pending != "" {
				reportStep(ctx, "[%d/%d] %s needs action: %s", step, total, r.Name, fresh.Pending)
				pending = true
				blocked[r.ID] = fresh.Pending
				break
			}
			if op.Action != "remove" && fresh.ApplyBlocked != "" {
				return result, fmt.Errorf("%s cannot be applied: %s", r.Name, fresh.ApplyBlocked)
			}
			if op.Action == "repair" && fresh.Healthy {
				reportStep(ctx, "[%d/%d] %s is already healthy", step, total, r.Name)
				receipt.After, receipt.Status, receipt.Reason = fresh, "ready", "prerequisite repair restored health"
				state.Receipts[r.ID] = receipt
				break
			}
			if op.Action == "adopt" && !fresh.Adoptable {
				return result, errors.New("provider can no longer preserve the baseline for adoption")
			}
			replacingOwned := op.Action == "adopt" && receipt.Ownership == "created" && receipt.Recovery != "" && receipt.After.Provider == fresh.Provider
			reclaiming := op.Action == "install" && receipt.After.RemovalDeferred && removalCompleted(receipt, fresh)
			acquiringOwnership := reclaiming || op.Action == "adopt" && !replacingOwned || (!fresh.Present || introduced) && receipt.Ownership != "created"
			if acquiringOwnership {
				before := fresh
				if reclaiming {
					before = receipt.Before
				}
				if introduced {
					before = op.Observed
				}
				receipt = Receipt{Ownership: "uncertain", Before: before, After: Observation{Preserved: slices.Clone(fresh.Preserved)}, Adopted: op.Action == "adopt"}
			}
			if receipt.Recovery == "" {
				receipt.Recovery = filepath.Join("recovery", plan.ID, r.ID)
			}
			if op.Action == "remove" {
				receipt.After = fresh
			}
			receipt.OperationID, err = digest(struct{ Plan, Resource, Action string }{plan.ID, r.ID, op.Action})
			if err != nil {
				return result, err
			}
			receipt.Status = "in-progress"
			state.Receipts[r.ID] = receipt
			state.Transaction.Next, state.Transaction.InFlight = index, r.ID
			if err := SaveState(statePath, state); err != nil {
				return result, err
			}
			var after Observation
			if op.Action == "remove" {
				after, err = driver.Remove(ctx, r, receipt)
				if err == nil {
					after, err = driver.Observe(ctx, r, receipt)
				}
				if err == nil && !removalCompleted(receipt, after) {
					err = fmt.Errorf("%s removal did not restore its baseline or prove absence", r.Name)
				}
			} else {
				after, err = driver.Apply(ctx, r, op, receipt)
			}
			if err == nil && op.Action != "remove" && after.Pending == "" && (!after.Present || !after.Healthy) {
				err = fmt.Errorf("%s did not pass post-install verification", r.Name)
			}
			if err == nil && after.Present && (after.Identity == "" || after.Provider == "" || after.Fingerprint == "") {
				err = fmt.Errorf("%s returned incomplete post-operation evidence", r.Name)
			}
			if err == nil && op.Action != "remove" && after.Present && after.CompletedOperation != receipt.OperationID {
				err = fmt.Errorf("%s lacks provider-bound completion evidence for the approved operation", r.Name)
			}
			if err != nil {
				reportStep(ctx, "[%d/%d] %s failed after %s", step, total, r.Name, formatElapsed(time.Since(started)))
				return result, fmt.Errorf("%s: %w; recovery journal retained", r.Name, err)
			}
			reportStep(ctx, "[%d/%d] %s done in %s", step, total, r.Name, formatElapsed(time.Since(started)))
			if op.Action == "remove" {
				removed[r.ID] = receipt
				state.Receipts[r.ID] = removedReceipt(receipt, after)
			} else {
				if acquiringOwnership && after.Present {
					receipt.Ownership = "created"
				}
				receipt.After, receipt.Status, receipt.Reason = after, "ready", ""
				if after.Pending != "" {
					pending = true
					blocked[r.ID] = after.Pending
					receipt.Status, receipt.Reason = "needs-action", after.Pending
				}
				state.Receipts[r.ID] = receipt
			}
		default:
			return result, fmt.Errorf("unknown planned action %q", op.Action)
		}
		state.Transaction.Next, state.Transaction.InFlight = index+1, ""
		state.Transaction.Pending = blocked
		if err := SaveState(statePath, state); err != nil {
			return result, err
		}
		if r.ReplanAfter && (op.Action == "install" || op.Action == "repair" || op.Action == "update") && blocked[r.ID] == "" {
			result.Status = "needs-action"
			result.Message = r.Name + " is ready. Resume to review the newly available provider inventory before continuing."
			return result, nil
		}
	}
	reportStep(ctx, "Verifying the resulting installation")
	final, err := observeResources(ctx, c, target, state, Request{Selected: plan.Selected, Keep: plan.Keep}, driver)
	if err != nil {
		return result, err
	}
	wanted, err := c.Closure(append(append([]string{}, plan.Selected...), plan.Keep...), target)
	if err != nil {
		return result, err
	}
	for _, id := range wanted {
		r, _ := c.Resource(id)
		if r.Action == "" || blocked[id] != "" {
			continue
		}
		o := final[id]
		if o.Pending != "" {
			pending = true
			blocked[id] = o.Pending
			receipt := state.Receipts[id]
			if receipt.Status != "removed" {
				receipt.Status, receipt.Reason = "needs-action", o.Pending
				state.Receipts[id] = receipt
			}
		} else if !o.Present || !o.Healthy {
			return result, fmt.Errorf("%s failed final verification; recovery journal retained", r.Name)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(removed)) {
		r, _ := c.Resource(id)
		receipt := removed[id]
		after, err := driver.Observe(ctx, r, receipt)
		if err != nil || !removalCompleted(receipt, after) {
			if receipt.Status != "removed" {
				receipt.Status, receipt.Reason = "failed", "removed resource reappeared or could not be verified"
				state.Receipts[id] = receipt
			}
			return result, errors.Join(fmt.Errorf("%s failed final removal verification", r.Name), err)
		}
		state.Receipts[id] = removedReceipt(receipt, after)
	}
	for _, op := range plan.Operations {
		if blocked[op.Resource] != "" {
			continue
		}
		expected := op.Observed
		switch op.Action {
		case "keep", "retain":
		case "install", "repair", "update", "adopt":
			expected = state.Receipts[op.Resource].After
		default:
			continue
		}
		after, found := final[op.Resource]
		if !found || !sameArtifact(expected, after) || expected.Healthy && !after.Healthy || expected.Pending == "" && after.Pending != "" {
			receipt := state.Receipts[op.Resource]
			if receipt.Status != "removed" {
				receipt.Status, receipt.Reason = "failed", "final preservation check found an unapproved resource change"
				state.Receipts[op.Resource] = receipt
			}
			return result, fmt.Errorf("%s failed final preservation verification; recovery journal retained", op.Resource)
		}
	}
	if provider, ok := driver.(InventoryDriver); ok {
		if err := provider.VerifyInventory(ctx, c, target, state, plan); err != nil {
			return result, fmt.Errorf("final provider inventory verification failed; recovery journal retained: %w", err)
		}
	}
	for id, receipt := range state.Receipts {
		if after, ok := final[id]; ok && receipt.Status == "removed" && !after.Unknown {
			if receipt.After.RemovalDeferred && removalCompleted(receipt, after) {
				state.Receipts[id] = removedReceipt(receipt, after)
			} else if sameArtifact(receipt.After, after) {
				receipt.After.Preserved = slices.Clone(after.Preserved)
				state.Receipts[id] = receipt
			}
		}
	}
	preserved, err := finalizeTransaction(ctx, driver, plan, &state)
	if err != nil {
		return result, fmt.Errorf("provider finalization failed; recovery journal retained: %w", err)
	}
	state.Selected, state.Keep = plan.Selected, plan.Keep
	state.Generation++
	if pending {
		state.Transaction.Pending = blocked
	} else {
		state.Transaction = nil
		for id, receipt := range state.Receipts {
			if receipt.Status == "removed" && !receipt.After.Present && len(receipt.After.Preserved) == 0 {
				delete(state.Receipts, id)
			}
		}
	}
	if err := SaveState(statePath, state); err != nil {
		return result, err
	}
	result.Status = "ready"
	if pending {
		reasons := []string{}
		for id, reason := range blocked {
			reasons = append(reasons, id+": "+reason)
		}
		for id, receipt := range state.Receipts {
			if receipt.Status == "needs-action" {
				reasons = append(reasons, id+": "+receipt.Reason)
			}
		}
		result.Status, result.Message = "needs-action", strings.Join(sortedUnique(reasons), "\n")
	}
	for _, path := range ExistingPreservedPaths(sortedUnique(append(preserved, preservedPaths(state)...))) {
		result.Message += "\nPreserved files for inspection: " + path
	}
	unverified, notes := []string{}, []string{}
	for _, observation := range final {
		unverified = append(unverified, observation.UnverifiedApplications...)
		notes = append(notes, observation.Notes...)
	}
	for _, name := range sortedUnique(unverified) {
		result.Message += "\nExternal application not exercised: " + name
	}
	for _, note := range sortedUnique(notes) {
		result.Message += "\nNote: " + note
	}
	result.Message = strings.TrimSpace(result.Message)
	return result, nil
}

func finalizeTransaction(ctx context.Context, driver Driver, plan Plan, state *State) ([]string, error) {
	provider, ok := driver.(TransactionDriver)
	if !ok {
		return nil, nil
	}
	report, err := provider.FinishTransaction(ctx, plan, state.Receipts)
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for id, saved := range report {
		paths = append(paths, saved...)
		if receipt, recorded := state.Receipts[id]; recorded {
			receipt.After.Preserved = sortedUnique(append(receipt.After.Preserved, saved...))
			state.Receipts[id] = receipt
		}
	}
	return sortedUnique(paths), nil
}

func journalRequired(plan Plan, receipts map[string]Receipt, operation string) bool {
	for id, receipt := range receipts {
		if receipt.OperationID != operation {
			continue
		}
		if receipt.Status == "in-progress" {
			return true
		}
		for _, op := range plan.Operations {
			if op.Resource != id || receipt.Status != "ready" && receipt.Status != "removed" {
				continue
			}
			if op.Observed.CompletedOperation == operation {
				return true
			}
			expected, err := digest(struct{ Plan, Resource, Action string }{plan.ID, id, op.Action})
			if err == nil && expected == operation {
				return true
			}
		}
	}
	return false
}

func requireCompletedJournals(plan Plan, receipts map[string]Receipt, provider, directory string) error {
	for _, receipt := range receipts {
		if receipt.OperationID == "" || receipt.Status != "ready" && receipt.Status != "removed" {
			continue
		}
		if receipt.After.Provider != provider && receipt.Before.Provider != provider || !journalRequired(plan, receipts, receipt.OperationID) {
			continue
		}
		path := filepath.Join(directory, receipt.OperationID+".json")
		if _, err := readDocument(path); err != nil {
			return fmt.Errorf("required completion journal unavailable at %s; preserve this transaction: %w", path, err)
		}
	}
	return nil
}

func ExistingPreservedPaths(paths []string) []string {
	kept := []string{}
	for _, path := range paths {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			continue
		}
		kept = append(kept, path)
	}
	return kept
}

func preservedPaths(state State) []string {
	paths := []string{}
	for _, receipt := range state.Receipts {
		paths = append(paths, receipt.After.Preserved...)
	}
	return sortedUnique(paths)
}

func baselineRestored(before, after Observation) bool {
	return !before.Unknown && !after.Unknown && after.Pending == "" && before.Present == after.Present && (!before.Present || sameArtifact(before, after))
}

func introducedByEarlierOperation(plan Plan, state State, index int, op Operation, fresh Observation) bool {
	if op.Action != "install" || op.Observed.Unknown || op.Observed.Present || fresh.Unknown || !fresh.Present || !fresh.Healthy || fresh.Pending != "" || fresh.Provider != op.Observed.Provider || fresh.Identity != op.Observed.Identity || fresh.Scope != op.Observed.Scope || fresh.Privileged != op.Observed.Privileged || fresh.CompletedOperation == "" {
		return false
	}
	for _, earlier := range plan.Operations[:index] {
		if earlier.Action != "install" && earlier.Action != "update" && earlier.Action != "repair" {
			continue
		}
		id, err := digest(struct{ Plan, Resource, Action string }{plan.ID, earlier.Resource, earlier.Action})
		receipt := state.Receipts[earlier.Resource]
		if err == nil && id == fresh.CompletedOperation && receipt.OperationID == id && receipt.Status == "ready" && receipt.After.CompletedOperation == id {
			return true
		}
	}
	return false
}

func removalCompleted(receipt Receipt, after Observation) bool {
	if baselineRestored(receipt.Before, after) {
		return true
	}
	return !receipt.Before.Unknown && !receipt.Before.Present && !after.Unknown && after.Pending == "" && after.RemovalDeferred && after.Present && len(after.Preserved) > 0 && receipt.OperationID != "" && after.CompletedOperation == receipt.OperationID && sameArtifact(receipt.After, after)
}
