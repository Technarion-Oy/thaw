package tasks

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"thaw/internal/snowflake"
	"time"
)

// FinalizabilityRow describes a task and whether it can serve as a finalizer.
type FinalizabilityRow struct {
	Name           string `json:"name"`
	DisabledReason string `json:"disabledReason"`
}

// StatusRow holds the current state and last-run information for a single task.
type StatusRow struct {
	Name         string `json:"name"`
	TaskState    string `json:"taskState"`
	Predecessors string `json:"predecessors"`
	LastRunState string `json:"lastRunState"`
	LastRunTime  string `json:"lastRunTime"`
	ErrorMsg     string `json:"errorMsg"`
	Finalize     string `json:"finalize"`
}

// StatusesResult wraps the per-task rows and an optional history-query error message.
type StatusesResult struct {
	Rows         []StatusRow `json:"rows"`
	HistoryError string      `json:"historyError"`
}

// TaskHistoryRow holds a single row from INFORMATION_SCHEMA.TASK_HISTORY().
type TaskHistoryRow struct {
	Name          string `json:"name"`
	State         string `json:"state"`
	ReturnValue   string `json:"returnValue"`
	ScheduledTime string `json:"scheduledTime"`
	StartTime     string `json:"startTime"`
	EndTime       string `json:"endTime"`
	ErrorCode     string `json:"errorCode"`
	ErrorMessage  string `json:"errorMessage"`
	RunID         string `json:"runId"`
	RootTaskID    string `json:"rootTaskId"`
}

// GetTaskRunHistory returns the execution history for a task from INFORMATION_SCHEMA.TASK_HISTORY().
// For root tasks (isRoot=true), it fetches all child task executions grouped by SCHEDULED_TIME.
// For child/standalone tasks, it fetches only that task's history.
func GetTaskRunHistory(ctx context.Context, client *snowflake.Client, database, schema, taskName string, isRoot bool, days int) ([]TaskHistoryRow, error) {
	if days <= 0 {
		days = 1
	}

	quotedDB := snowflake.QuoteIdent(database)

	// For root tasks, look up the task ID via SHOW TASKS so we can use ROOT_TASK_ID
	// (TASK_HISTORY accepts ROOT_TASK_ID but not ROOT_TASK_NAME).
	// For non-root tasks, TASK_NAME accepts a plain unqualified name.
	var filterClause string
	if isRoot {
		showSQL := fmt.Sprintf("SHOW TASKS LIKE '%s' IN SCHEMA %s",
			snowflake.EscapeLikePattern(taskName), snowflake.Qualify(database, schema))
		showRes, err := client.Execute(ctx, showSQL)
		if err != nil {
			return nil, fmt.Errorf("failed to look up task ID: %w", err)
		}
		nameIdx := snowflake.ColIdx(showRes.Columns, "name")
		idIdx := snowflake.ColIdx(showRes.Columns, "id")
		if idIdx < 0 || nameIdx < 0 || len(showRes.Rows) == 0 {
			return nil, fmt.Errorf("task %q not found in %s.%s", taskName, database, schema)
		}
		// SHOW TASKS LIKE is case-insensitive and may return multiple rows;
		// find the exact match by name.
		var taskID string
		for _, r := range showRes.Rows {
			if strings.EqualFold(snowflake.Cell(r, nameIdx), taskName) {
				taskID = snowflake.Cell(r, idIdx)
				break
			}
		}
		if taskID == "" {
			return nil, fmt.Errorf("task %q not found in %s.%s", taskName, database, schema)
		}
		filterClause = fmt.Sprintf("ROOT_TASK_ID => '%s'", snowflake.EscapeStringLit(taskID))
	} else {
		filterClause = fmt.Sprintf("TASK_NAME => '%s'", snowflake.EscapeStringLit(taskName))
	}

	sql := fmt.Sprintf(
		`SELECT * FROM TABLE(%s.INFORMATION_SCHEMA.TASK_HISTORY(`+
			`%s,`+
			`SCHEDULED_TIME_RANGE_START => DATEADD('day', -%d, CURRENT_TIMESTAMP()),`+
			`RESULT_LIMIT => 10000))`+
			` ORDER BY SCHEDULED_TIME DESC NULLS FIRST, QUERY_START_TIME ASC NULLS LAST`,
		quotedDB, filterClause, days)

	res, err := client.Execute(ctx, sql)
	if err != nil {
		return nil, fmt.Errorf("failed to query task history: %w", err)
	}

	nameIdx := snowflake.ColIdx(res.Columns, "name", "task_name")
	stateIdx := snowflake.ColIdx(res.Columns, "state", "run_status")
	retIdx := snowflake.ColIdx(res.Columns, "return_value")
	schedIdx := snowflake.ColIdx(res.Columns, "scheduled_time")
	startIdx := snowflake.ColIdx(res.Columns, "query_start_time", "start_time")
	endIdx := snowflake.ColIdx(res.Columns, "completed_time", "end_time")
	ecIdx := snowflake.ColIdx(res.Columns, "error_code")
	emIdx := snowflake.ColIdx(res.Columns, "error_message", "exception_text")
	ridIdx := snowflake.ColIdx(res.Columns, "run_id")
	rtidIdx := snowflake.ColIdx(res.Columns, "root_task_id")

	rows := make([]TaskHistoryRow, 0, len(res.Rows))
	for _, row := range res.Rows {
		rows = append(rows, TaskHistoryRow{
			Name:          snowflake.Cell(row, nameIdx),
			State:         snowflake.Cell(row, stateIdx),
			ReturnValue:   snowflake.Cell(row, retIdx),
			ScheduledTime: cellTimeUTC(row, schedIdx),
			StartTime:     cellTimeUTC(row, startIdx),
			EndTime:       cellTimeUTC(row, endIdx),
			ErrorCode:     snowflake.Cell(row, ecIdx),
			ErrorMessage:  snowflake.Cell(row, emIdx),
			RunID:         snowflake.Cell(row, ridIdx),
			RootTaskID:    snowflake.Cell(row, rtidIdx),
		})
	}
	return rows, nil
}

// cellTime extracts a time.Time cell with bounds checking, returning the zero
// time when the column is absent or not a time.Time.
func cellTime(row []any, idx int) time.Time {
	if idx < 0 || idx >= len(row) {
		return time.Time{}
	}
	if t, ok := row[idx].(time.Time); ok {
		return t
	}
	return time.Time{}
}

// cellTimeUTC formats a timestamp cell as RFC3339 in UTC, returning "" for
// missing columns, nil, or zero time.Time values. Non-time values fall back to
// snowflake.CellString.
func cellTimeUTC(row []any, idx int) string {
	if idx < 0 || idx >= len(row) || row[idx] == nil {
		return ""
	}
	if t, ok := row[idx].(time.Time); ok {
		if t.IsZero() {
			return ""
		}
		return t.UTC().Format(time.RFC3339)
	}
	return snowflake.CellString(row[idx])
}

// cellList reads a list-typed SHOW column (such as predecessors) as a string.
// If gosnowflake returns a Go slice, elements are comma-joined inside brackets
// so snowflake.ParseQualifiedNameList can split them; otherwise it delegates to
// snowflake.Cell.
func cellList(row []any, idx int) string {
	if idx < 0 || idx >= len(row) || row[idx] == nil {
		return ""
	}
	if s, ok := row[idx].([]any); ok {
		parts := make([]string, 0, len(s))
		for _, el := range s {
			if el != nil {
				parts = append(parts, snowflake.CellString(el))
			}
		}
		return "[" + strings.Join(parts, ",") + "]"
	}
	return snowflake.Cell(row, idx)
}

// formatPredecessor quotes a task predecessor reference for SQL. Single-part
// names are qualified with database and schema; multi-part references are split
// quote-aware via snowflake.SplitQualifiedName and re-quoted via
// snowflake.Qualify so literal dots inside quoted identifiers survive intact.
// Unquoted dotted references containing non-bare segments (e.g. DB.SCH.my-task)
// fall back to dot-splitting so each segment is quoted individually rather than
// collapsing the whole FQN into one task name.
func formatPredecessor(database, schema, pred string) string {
	p := strings.TrimSpace(pred)
	if p == "" {
		return ""
	}
	if parts, err := snowflake.SplitQualifiedName(p, 3); err == nil && len(parts) > 0 {
		if len(parts) == 1 {
			return snowflake.Qualify(database, schema, parts[0].Text)
		}
		names := make([]string, len(parts))
		for i, part := range parts {
			names[i] = part.Text
		}
		return snowflake.Qualify(names...)
	}
	if !strings.Contains(p, `"`) && strings.Contains(p, ".") {
		rawParts := strings.Split(p, ".")
		names := make([]string, 0, len(rawParts))
		for _, part := range rawParts {
			if t := strings.TrimSpace(part); t != "" {
				names = append(names, t)
			}
		}
		if len(names) == 0 {
			return ""
		}
		if len(names) == 1 {
			return snowflake.Qualify(database, schema, names[0])
		}
		return snowflake.Qualify(names...)
	}
	clean := snowflake.QualifiedLeafName(p)
	if clean == "" {
		return ""
	}
	return snowflake.Qualify(database, schema, clean)
}

// buildTaskChildren indexes a SHOW TASKS result into parent→children edges
// (keyed by upper-cased parent name) and an upper-cased→original task name map.
func buildTaskChildren(res *snowflake.QueryResult) (children map[string][]string, taskNames map[string]string, hasNameCol bool) {
	nameIdx := snowflake.ColIdx(res.Columns, "name")
	predsIdx := snowflake.ColIdx(res.Columns, "predecessors", "predecessor")
	if nameIdx < 0 {
		return nil, nil, false
	}

	children = make(map[string][]string)
	taskNames = make(map[string]string)
	for _, row := range res.Rows {
		name := snowflake.Cell(row, nameIdx)
		if name == "" {
			continue
		}
		taskNames[strings.ToUpper(name)] = name
		for _, parent := range parsePredecessorRefs(cellList(row, predsIdx)) {
			children[parent] = append(children[parent], name)
		}
	}
	return children, taskNames, true
}

// CloneChildTask clones a task and replaces its predecessors.
// caseSensitive controls whether newName is double-quoted (true) or left unquoted when valid (false).
func CloneChildTask(ctx context.Context, client *snowflake.Client, database, schema, oldName, newName string, caseSensitive bool, newPredecessors []string) error {
	fqnOld := snowflake.Qualify(database, schema, oldName)
	fqnNew := snowflake.QualifyOrBare(database, schema, newName, caseSensitive)

	showSQL := fmt.Sprintf("SHOW TASKS LIKE '%s' IN SCHEMA %s", snowflake.EscapeLikePattern(oldName), snowflake.Qualify(database, schema))
	res, err := client.Execute(ctx, showSQL)
	if err != nil {
		return fmt.Errorf("failed to fetch original task details: %w", err)
	}

	var oldPredecessors []string
	predsIdx := snowflake.ColIdx(res.Columns, "predecessors", "predecessor")
	nameIdx := snowflake.ColIdx(res.Columns, "name")

	if predsIdx >= 0 && nameIdx >= 0 {
		for _, row := range res.Rows {
			if strings.EqualFold(snowflake.Cell(row, nameIdx), oldName) {
				for _, p := range snowflake.ParseQualifiedNameList(cellList(row, predsIdx)) {
					if formatted := formatPredecessor(database, schema, p); formatted != "" {
						oldPredecessors = append(oldPredecessors, formatted)
					}
				}
				break
			}
		}
	}

	cloneSQL := fmt.Sprintf("CREATE TASK %s CLONE %s", fqnNew, fqnOld)
	if _, err := client.Execute(ctx, cloneSQL); err != nil {
		return fmt.Errorf("failed to clone task %q: %w", oldName, err)
	}

	if len(oldPredecessors) > 0 {
		removeSQL := fmt.Sprintf("ALTER TASK %s REMOVE AFTER %s", fqnNew, strings.Join(oldPredecessors, ", "))
		if _, err := client.Execute(ctx, removeSQL); err != nil {
			_, _ = client.Execute(ctx, fmt.Sprintf("DROP TASK IF EXISTS %s", fqnNew))
			return fmt.Errorf("failed to remove original predecessors from cloned task: %w", err)
		}
	}

	if len(newPredecessors) > 0 {
		var preds []string
		for _, p := range newPredecessors {
			if formatted := formatPredecessor(database, schema, p); formatted != "" {
				preds = append(preds, formatted)
			}
		}
		if len(preds) > 0 {
			alterSQL := fmt.Sprintf("ALTER TASK %s ADD AFTER %s", fqnNew, strings.Join(preds, ", "))
			if _, err := client.Execute(ctx, alterSQL); err != nil {
				_, _ = client.Execute(ctx, fmt.Sprintf("DROP TASK IF EXISTS %s", fqnNew))
				return fmt.Errorf("failed to attach new predecessors to cloned task: %w", err)
			}
		}
	}
	return nil
}

// suspendIfRunning suspends the named task if its current state is STARTED.
// Snowflake requires a task to be suspended before its AFTER list can be modified.
func suspendIfRunning(ctx context.Context, client *snowflake.Client, database, schema, taskName string) error {
	escName := snowflake.EscapeLikePattern(taskName)
	res, err := client.Execute(ctx, fmt.Sprintf(
		"SHOW TASKS LIKE '%s' IN SCHEMA %s", escName, snowflake.Qualify(database, schema)))
	if err != nil {
		return fmt.Errorf("failed to check state for task %q: %w", taskName, err)
	}
	nameIdx := snowflake.ColIdx(res.Columns, "name")
	stateIdx := snowflake.ColIdx(res.Columns, "state")
	if nameIdx < 0 || stateIdx < 0 {
		return nil
	}
	for _, row := range res.Rows {
		if !strings.EqualFold(snowflake.Cell(row, nameIdx), taskName) {
			continue
		}
		if strings.EqualFold(snowflake.Cell(row, stateIdx), "STARTED") {
			fqn := snowflake.Qualify(database, schema, taskName)
			if _, err := client.Execute(ctx, fmt.Sprintf("ALTER TASK IF EXISTS %s SUSPEND", fqn)); err != nil {
				return fmt.Errorf("failed to suspend task %q: %w", taskName, err)
			}
		}
		break
	}
	return nil
}

// RemoveParents removes the given parent tasks from the AFTER list of taskName via
// ALTER TASK … REMOVE AFTER.  The task is suspended first if it is currently running;
// the caller is responsible for resuming it afterwards if desired.
func RemoveParents(ctx context.Context, client *snowflake.Client, database, schema, taskName string, parents []string) error {
	if len(parents) == 0 {
		return nil
	}
	fqn := snowflake.Qualify(database, schema, taskName)
	if err := suspendIfRunning(ctx, client, database, schema, taskName); err != nil {
		return err
	}
	preds := make([]string, 0, len(parents))
	for _, p := range parents {
		preds = append(preds, snowflake.Qualify(database, schema, p))
	}
	if _, err := client.Execute(ctx, fmt.Sprintf("ALTER TASK %s REMOVE AFTER %s", fqn, strings.Join(preds, ", "))); err != nil {
		return fmt.Errorf("failed to remove predecessors from task %q: %w", taskName, err)
	}
	return nil
}

// AddParents appends the given parent tasks to the AFTER list of taskName via
// ALTER TASK … ADD AFTER.  The task is suspended first if it is currently running;
// the caller is responsible for resuming it afterwards if desired.
func AddParents(ctx context.Context, client *snowflake.Client, database, schema, taskName string, parents []string) error {
	if len(parents) == 0 {
		return nil
	}
	fqn := snowflake.Qualify(database, schema, taskName)
	if err := suspendIfRunning(ctx, client, database, schema, taskName); err != nil {
		return err
	}
	preds := make([]string, 0, len(parents))
	for _, p := range parents {
		preds = append(preds, snowflake.Qualify(database, schema, p))
	}
	if _, err := client.Execute(ctx, fmt.Sprintf("ALTER TASK %s ADD AFTER %s", fqn, strings.Join(preds, ", "))); err != nil {
		return fmt.Errorf("failed to add predecessors to task %q: %w", taskName, err)
	}
	return nil
}

// SuspendGraph suspends the root task first (to stop new run scheduling), then
// suspends every descendant found via BFS over SHOW TASKS.
func SuspendGraph(ctx context.Context, client *snowflake.Client, database, schema, taskName string) error {
	fqn := snowflake.Qualify(database, schema, taskName)
	if _, err := client.Execute(ctx, fmt.Sprintf("ALTER TASK IF EXISTS %s SUSPEND", fqn)); err != nil {
		return err
	}

	res, err := client.Execute(ctx, fmt.Sprintf("SHOW TASKS IN SCHEMA %s", snowflake.Qualify(database, schema)))
	if err != nil {
		return err
	}

	children, taskNames, ok := buildTaskChildren(res)
	if !ok {
		return nil
	}

	rootUpper := strings.ToUpper(taskName)
	visited := map[string]bool{rootUpper: true}
	queue := []string{rootUpper}
	var descendants []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, child := range children[cur] {
			cu := strings.ToUpper(child)
			if !visited[cu] {
				visited[cu] = true
				descendants = append(descendants, child)
				queue = append(queue, cu)
			}
		}
	}

	for _, child := range descendants {
		if orig, ok := taskNames[strings.ToUpper(child)]; ok {
			child = orig
		}
		if _, err := client.Execute(ctx, fmt.Sprintf("ALTER TASK IF EXISTS %s SUSPEND", snowflake.Qualify(database, schema, child))); err != nil {
			return fmt.Errorf("suspending child task %q: %w", child, err)
		}
	}
	return nil
}

// ListFinalizableTasks returns every task in the schema along with an eligibility verdict.
func ListFinalizableTasks(ctx context.Context, client *snowflake.Client, database, schema string) ([]FinalizabilityRow, error) {
	res, err := client.Execute(ctx, fmt.Sprintf("SHOW TASKS IN SCHEMA %s", snowflake.Qualify(database, schema)))
	if err != nil {
		return nil, err
	}

	nameIdx := snowflake.ColIdx(res.Columns, "name")
	predsIdx := snowflake.ColIdx(res.Columns, "predecessors", "predecessor")
	schedIdx := snowflake.ColIdx(res.Columns, "schedule")
	finalizeIdx := snowflake.ColIdx(res.Columns, "finalize", "finalize_task")

	if nameIdx < 0 {
		return nil, nil
	}

	type taskMeta struct {
		name, schedule, finalize string
		preds                    []string
	}
	metas := make([]taskMeta, 0, len(res.Rows))
	for _, row := range res.Rows {
		name := snowflake.Cell(row, nameIdx)
		if name == "" {
			continue
		}
		metas = append(metas, taskMeta{
			name:     name,
			preds:    parsePredecessorRefs(cellList(row, predsIdx)),
			schedule: snowflake.Cell(row, schedIdx),
			finalize: snowflake.Cell(row, finalizeIdx),
		})
	}

	hasChildren := make(map[string]bool, len(metas))
	for _, r := range metas {
		for _, parent := range r.preds {
			hasChildren[parent] = true
		}
	}

	var eligible, disabled []FinalizabilityRow
	for _, r := range metas {
		var reason string
		switch {
		case len(r.preds) > 0:
			reason = "Already a child task (has predecessors)"
		case r.schedule != "" && !strings.EqualFold(r.schedule, "null"):
			reason = "Has its own schedule"
		case hasChildren[strings.ToUpper(r.name)]:
			reason = "Has child tasks"
		case r.finalize != "" && !strings.EqualFold(r.finalize, "null"):
			reason = "Already a finalizer for another task"
		}
		row := FinalizabilityRow{Name: r.name, DisabledReason: reason}
		if reason == "" {
			eligible = append(eligible, row)
		} else {
			disabled = append(disabled, row)
		}
	}
	return append(eligible, disabled...), nil
}

// HasChildren reports whether any task in the schema lists taskName as a predecessor.
func HasChildren(ctx context.Context, client *snowflake.Client, database, schema, taskName string) (bool, error) {
	res, err := client.Execute(ctx, fmt.Sprintf("SHOW TASKS IN SCHEMA %s", snowflake.Qualify(database, schema)))
	if err != nil {
		return false, err
	}
	predsIdx := snowflake.ColIdx(res.Columns, "predecessors", "predecessor")
	if predsIdx < 0 {
		return false, nil
	}

	upper := strings.ToUpper(taskName)
	for _, row := range res.Rows {
		for _, parent := range parsePredecessorRefs(cellList(row, predsIdx)) {
			if parent == upper {
				return true, nil
			}
		}
	}
	return false, nil
}

// EnableDependents resumes the named task and all of its descendants in post-order.
func EnableDependents(ctx context.Context, client *snowflake.Client, database, schema, taskName string) error {
	res, err := client.Execute(ctx, fmt.Sprintf("SHOW TASKS IN SCHEMA %s", snowflake.Qualify(database, schema)))
	if err != nil {
		return err
	}

	children, taskNames, ok := buildTaskChildren(res)
	if !ok {
		_, err = client.Execute(ctx, fmt.Sprintf("ALTER TASK IF EXISTS %s RESUME", snowflake.Qualify(database, schema, taskName)))
		return err
	}

	rootUpper := strings.ToUpper(taskName)
	visited := map[string]bool{rootUpper: true}
	bfsOrder := []string{rootUpper}
	queue := []string{rootUpper}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, child := range children[cur] {
			cu := strings.ToUpper(child)
			if !visited[cu] {
				visited[cu] = true
				bfsOrder = append(bfsOrder, cu)
				queue = append(queue, cu)
			}
		}
	}

	for i := len(bfsOrder) - 1; i >= 0; i-- {
		upper := bfsOrder[i]
		name := upper
		if orig, ok := taskNames[upper]; ok {
			name = orig
		}
		if _, err := client.Execute(ctx, fmt.Sprintf("ALTER TASK IF EXISTS %s RESUME", snowflake.Qualify(database, schema, name))); err != nil {
			return fmt.Errorf("resuming task %q: %w", name, err)
		}
	}
	return nil
}

// DropTree suspends and drops the named task and all of its descendants.
func DropTree(ctx context.Context, client *snowflake.Client, database, schema, taskName string) error {
	res, err := client.Execute(ctx, fmt.Sprintf("SHOW TASKS IN SCHEMA %s", snowflake.Qualify(database, schema)))
	if err != nil {
		return err
	}

	childrenOf, taskNames, ok := buildTaskChildren(res)
	if !ok {
		return fmt.Errorf("SHOW TASKS did not return a name column")
	}

	var dropOrder []string
	visited := make(map[string]bool)
	var dfs func(name string)
	dfs = func(name string) {
		upper := strings.ToUpper(name)
		if visited[upper] {
			return
		}
		visited[upper] = true
		for _, child := range childrenOf[upper] {
			dfs(child)
		}
		if orig, ok := taskNames[upper]; ok {
			name = orig
		}
		dropOrder = append(dropOrder, name)
	}
	dfs(taskName)

	for _, name := range dropOrder {
		fqn := snowflake.Qualify(database, schema, name)
		_, _ = client.Execute(ctx, fmt.Sprintf("ALTER TASK IF EXISTS %s SUSPEND", fqn))
		if _, err := client.Execute(ctx, fmt.Sprintf("DROP TASK IF EXISTS %s", fqn)); err != nil {
			return fmt.Errorf("dropping task %q: %w", name, err)
		}
	}
	return nil
}

// TopologicalOrder holds the result of a Kahn's-algorithm topological sort
// over a task graph rooted at a given task.
type TopologicalOrder struct {
	// Tasks in dependency-safe order (root first, each task after all its predecessors).
	TopoOrder []string `json:"topoOrder"`
	// Finalizer task names (tasks whose Finalize field references the root).
	FinalizerNames []string `json:"finalizerNames"`
	// Suspend order: topological order + finalizers last.
	SuspendOrder []string `json:"suspendOrder"`
	// Resume order: reverse topological (leaves first, excl. root) + finalizers + root last.
	ResumeOrder []string `json:"resumeOrder"`
}

// parsePredecessorRefs parses the predecessors string from a SHOW TASKS row
// and returns the bare upper-cased task names. It delegates to
// snowflake.ParseQualifiedNameList (JSON array + ParseSqlListVerbatim) and
// snowflake.QualifiedLeafName (quote-aware SplitQualifiedName).
func parsePredecessorRefs(preds string) []string {
	refs := snowflake.ParseQualifiedNameList(preds)
	if len(refs) == 0 {
		return nil
	}
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		if name := snowflake.QualifiedLeafName(ref); name != "" {
			names = append(names, strings.ToUpper(name))
		}
	}
	if len(names) == 0 {
		return nil
	}
	return names
}

// GetTopologicalOrder computes a dependency-safe ordering of tasks in the graph
// rooted at rootName using Kahn's algorithm. rootName is matched case-insensitively.
// This is a pure function — no Snowflake connection required.
func GetTopologicalOrder(rows []StatusRow, rootName string) TopologicalOrder {
	empty := TopologicalOrder{
		TopoOrder:      []string{},
		FinalizerNames: []string{},
		SuspendOrder:   []string{},
		ResumeOrder:    []string{},
	}
	rootUpper := strings.ToUpper(rootName)

	byName := make(map[string]string)           // UPPER → original name
	childrenOf := make(map[string][]string)     // UPPER(parent) → [UPPER(child)]
	predecessorsOf := make(map[string][]string) // UPPER(child) → [UPPER(parent)]
	var finalizerNames []string

	for _, t := range rows {
		upper := strings.ToUpper(t.Name)
		byName[upper] = t.Name

		// Check if this task is a finalizer for the root.
		if finName := snowflake.QualifiedLeafName(t.Finalize); finName != "" && strings.EqualFold(finName, rootUpper) {
			finalizerNames = append(finalizerNames, t.Name)
		}

		for _, predUpper := range parsePredecessorRefs(t.Predecessors) {
			childrenOf[predUpper] = append(childrenOf[predUpper], upper)
			predecessorsOf[upper] = append(predecessorsOf[upper], predUpper)
		}
	}

	if _, ok := byName[rootUpper]; !ok {
		return empty
	}

	// Step 1: BFS from root to discover which tasks belong to this graph.
	included := make(map[string]bool)
	queue := []string{rootUpper}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if included[cur] {
			continue
		}
		included[cur] = true
		for _, child := range childrenOf[cur] {
			if !included[child] {
				queue = append(queue, child)
			}
		}
	}

	// Step 2: Kahn's algorithm within the included set.
	inDegree := make(map[string]int)
	for upper := range included {
		inDegree[upper] = 0
	}
	for upper := range included {
		for _, pred := range predecessorsOf[upper] {
			if included[pred] {
				inDegree[upper]++
			}
		}
	}

	topoOrder := make([]string, 0, len(included))
	var kahnQueue []string
	for upper, deg := range inDegree {
		if deg == 0 {
			kahnQueue = append(kahnQueue, upper)
		}
	}
	sort.Strings(kahnQueue) // Deterministic seed order for stable output across runs.
	for len(kahnQueue) > 0 {
		cur := kahnQueue[0]
		kahnQueue = kahnQueue[1:]
		topoOrder = append(topoOrder, byName[cur])
		var ready []string
		for _, child := range childrenOf[cur] {
			if !included[child] {
				continue
			}
			inDegree[child]--
			if inDegree[child] == 0 {
				ready = append(ready, child)
			}
		}
		sort.Strings(ready) // Deterministic order when multiple children become ready simultaneously.
		kahnQueue = append(kahnQueue, ready...)
	}

	// Filter finalizers to only those NOT already included in the BFS traversal.
	var filteredFinalizers []string
	for _, fn := range finalizerNames {
		if !included[strings.ToUpper(fn)] {
			filteredFinalizers = append(filteredFinalizers, fn)
		}
	}
	// Ensure non-nil for JSON serialization.
	if filteredFinalizers == nil {
		filteredFinalizers = []string{}
	}

	// Suspend: topological order (root first) + finalizers last.
	suspendOrder := make([]string, 0, len(topoOrder)+len(filteredFinalizers))
	suspendOrder = append(suspendOrder, topoOrder...)
	suspendOrder = append(suspendOrder, filteredFinalizers...)

	// Resume: reverse topological (leaves first, excl. root) + finalizers + root last.
	reversed := make([]string, len(topoOrder))
	for i, name := range topoOrder {
		reversed[len(topoOrder)-1-i] = name
	}
	resumeOrder := make([]string, 0, len(reversed)+len(filteredFinalizers))
	if len(reversed) > 1 {
		resumeOrder = append(resumeOrder, reversed[:len(reversed)-1]...)
	}
	resumeOrder = append(resumeOrder, filteredFinalizers...)
	if len(reversed) > 0 {
		resumeOrder = append(resumeOrder, reversed[len(reversed)-1])
	}

	return TopologicalOrder{
		TopoOrder:      topoOrder,
		FinalizerNames: filteredFinalizers,
		SuspendOrder:   suspendOrder,
		ResumeOrder:    resumeOrder,
	}
}

// ExportGraphDDLResult holds the output of a graph DDL export.
type ExportGraphDDLResult struct {
	// The assembled DDL script.
	DDL string `json:"ddl"`
	// Number of tasks whose DDL was successfully fetched.
	TaskCount int `json:"taskCount"`
	// Names of tasks whose DDL could not be fetched.
	FailedTasks []string `json:"failedTasks"`
}

// BuildGraphDDL is a pure function that assembles a DDL export script from
// a topological ordering and a map of task name → DDL text. Tasks present in
// the ordering but absent from ddlByName are treated as failed (skipped in
// the output but counted in FailedTasks).
func BuildGraphDDL(order TopologicalOrder, ddlByName map[string]string, database, schema string, includeSuspendResume bool) ExportGraphDDLResult {
	fqn := func(name string) string {
		return snowflake.Qualify(database, schema, name)
	}

	// Partition suspend-order tasks into succeeded / failed based on DDL presence.
	var succeeded []struct{ name, ddl string }
	var failedTasks []string
	for _, name := range order.SuspendOrder {
		if ddl, ok := ddlByName[name]; ok {
			succeeded = append(succeeded, struct{ name, ddl string }{name, ddl})
		} else {
			failedTasks = append(failedTasks, name)
		}
	}

	if len(succeeded) == 0 {
		if failedTasks == nil {
			failedTasks = []string{}
		}
		return ExportGraphDDLResult{FailedTasks: failedTasks}
	}

	var output string
	if includeSuspendResume {
		succeededNames := make(map[string]bool, len(succeeded))
		for _, s := range succeeded {
			succeededNames[strings.ToUpper(s.name)] = true
		}

		// Suspend lines (topological order: root first).
		var suspendLines []string
		for _, n := range order.SuspendOrder {
			if succeededNames[strings.ToUpper(n)] {
				suspendLines = append(suspendLines, "ALTER TASK IF EXISTS "+fqn(n)+" SUSPEND;")
			}
		}

		// DDL lines.
		var createLines []string
		for _, s := range succeeded {
			createLines = append(createLines, s.ddl)
		}

		// Resume lines (leaves first, root last).
		var resumeLines []string
		for _, n := range order.ResumeOrder {
			if succeededNames[strings.ToUpper(n)] {
				resumeLines = append(resumeLines, "ALTER TASK IF EXISTS "+fqn(n)+" RESUME;")
			}
		}

		output = "-- Suspend all tasks (root first)\n" +
			strings.Join(suspendLines, "\n") + "\n\n" +
			"-- Create / replace tasks (topological order)\n" +
			strings.Join(createLines, "\n\n") + "\n\n" +
			"-- Resume all tasks (leaves first, root last)\n" +
			strings.Join(resumeLines, "\n")
	} else {
		ddls := make([]string, len(succeeded))
		for i, s := range succeeded {
			ddls[i] = s.ddl
		}
		output = strings.Join(ddls, "\n\n")
	}

	if failedTasks == nil {
		failedTasks = []string{}
	}
	return ExportGraphDDLResult{
		DDL:         output,
		TaskCount:   len(succeeded),
		FailedTasks: failedTasks,
	}
}

// ExportGraphDDL fetches task statuses and DDL for every task in the graph
// rooted at rootName, then assembles a dependency-ordered DDL script.
func ExportGraphDDL(ctx context.Context, client *snowflake.Client, database, schema, rootName string, includeSuspendResume bool) (ExportGraphDDLResult, error) {
	result, err := GetStatuses(ctx, client, database, schema)
	if err != nil {
		return ExportGraphDDLResult{}, fmt.Errorf("fetching task statuses: %w", err)
	}

	order := GetTopologicalOrder(result.Rows, rootName)
	if len(order.SuspendOrder) == 0 {
		return ExportGraphDDLResult{
			DDL:         "",
			TaskCount:   0,
			FailedTasks: []string{},
		}, nil
	}

	// Fetch DDL for each task in parallel. Errors are non-fatal per task.
	// Semaphore limits concurrent Snowflake round-trips to avoid overwhelming
	// the session pool or hitting API rate limits on large graphs.
	const maxConcurrentDDL = 8
	sem := make(chan struct{}, maxConcurrentDDL)
	type ddlEntry struct {
		name string
		ddl  string
	}
	entries := make([]ddlEntry, len(order.SuspendOrder))
	var wg sync.WaitGroup
	for i, name := range order.SuspendOrder {
		wg.Add(1)
		go func(i int, name string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ddl, err := client.GetObjectDDL(ctx, database, schema, "task", name, "")
			if err != nil {
				slog.Warn("ExportGraphDDL: failed to fetch DDL for task",
					"task", name, "database", database, "schema", schema, "error", err)
				return
			}
			entries[i] = ddlEntry{name: name, ddl: ddl}
		}(i, name)
	}
	wg.Wait()

	ddlByName := make(map[string]string, len(order.SuspendOrder))
	for _, e := range entries {
		if e.name != "" {
			ddlByName[e.name] = e.ddl
		}
	}

	return BuildGraphDDL(order, ddlByName, database, schema, includeSuspendResume), nil
}

// GetStatuses returns the current state and last-run result for every task in the given schema.
func GetStatuses(ctx context.Context, client *snowflake.Client, database, schema string) (StatusesResult, error) {
	showRes, err := client.Execute(ctx, fmt.Sprintf("SHOW TASKS IN SCHEMA %s", snowflake.Qualify(database, schema)))
	if err != nil {
		return StatusesResult{}, err
	}

	nameIdx := snowflake.ColIdx(showRes.Columns, "name")
	stateIdx := snowflake.ColIdx(showRes.Columns, "state")
	predsIdx := snowflake.ColIdx(showRes.Columns, "predecessors", "predecessor")
	finalizeIdx := snowflake.ColIdx(showRes.Columns, "finalize", "finalize_task")
	taskRelIdx := snowflake.ColIdx(showRes.Columns, "task_relations")

	// finalizerByRootUpper maps UPPER(finalizer task bare-name) → root task name.
	// Populated from root tasks' task_relations.finalizerTask field. Used as a
	// fallback when the finalizer task's own finalize column is not populated
	// (occurs in some Snowflake versions).
	finalizerByRootUpper := map[string]string{}

	var rows []StatusRow
	nameMap := map[string]int{}
	for _, row := range showRes.Rows {
		name := snowflake.Cell(row, nameIdx)
		if name == "" {
			continue
		}
		finalize := ""
		if val := snowflake.Cell(row, finalizeIdx); val != "" && !strings.EqualFold(val, "null") {
			// gosnowflake may return the string "null" for SQL NULL VARIANT columns;
			// treat it the same as an empty value so the task_relations fallback fires.
			finalize = val
		}
		if finalize == "" && taskRelIdx >= 0 && taskRelIdx < len(row) {
			finalize = snowflake.ExtractVariantField(row[taskRelIdx], "finalize", "finalize_task")
		}
		// Always check task_relations for the finalizerTask field so we can identify
		// the finalizer from the ROOT task's perspective (fallback for older Snowflake).
		if taskRelIdx >= 0 && taskRelIdx < len(row) {
			if ft := snowflake.ExtractVariantField(row[taskRelIdx], "finalizertask"); ft != "" {
				if ftName := snowflake.QualifiedLeafName(ft); ftName != "" {
					finalizerByRootUpper[strings.ToUpper(ftName)] = name
				}
			}
		}
		nameMap[strings.ToUpper(name)] = len(rows)
		rows = append(rows, StatusRow{
			Name:         name,
			TaskState:    strings.ToUpper(snowflake.Cell(row, stateIdx)),
			Predecessors: cellList(row, predsIdx),
			Finalize:     finalize,
		})
	}

	// Second pass: fill in Finalize for finalizer tasks that were identified
	// from the root task's task_relations.finalizerTask but whose own finalize
	// column was empty (handles older Snowflake versions / missing columns).
	for ftUpper, rootName := range finalizerByRootUpper {
		if idx, ok := nameMap[ftUpper]; ok && rows[idx].Finalize == "" {
			rows[idx].Finalize = rootName
		}
	}

	// Fetch run history
	histSQL := fmt.Sprintf(
		`SELECT * FROM TABLE(%s.INFORMATION_SCHEMA.TASK_HISTORY(`+
			`SCHEDULED_TIME_RANGE_START => DATEADD('day', -7, CURRENT_TIMESTAMP()),`+
			`RESULT_LIMIT => 10000))`+
			` ORDER BY SCHEDULED_TIME DESC NULLS FIRST, COMPLETED_TIME DESC NULLS FIRST`,
		snowflake.QuoteIdent(database))

	histRes, histErr := client.Execute(ctx, histSQL)
	if histErr != nil {
		return StatusesResult{Rows: rows, HistoryError: histErr.Error()}, nil
	}

	tnIdx := snowflake.ColIdx(histRes.Columns, "task_name", "name")
	rsIdx := snowflake.ColIdx(histRes.Columns, "run_status", "state", "status")
	ctIdx := snowflake.ColIdx(histRes.Columns, "completed_time", "completion_time")
	qsIdx := snowflake.ColIdx(histRes.Columns, "query_start_time", "start_time")
	exIdx := snowflake.ColIdx(histRes.Columns, "exception_text", "error_message", "error_msg")
	scIdx := snowflake.ColIdx(histRes.Columns, "task_schema", "schema_name", "schema")

	type bestEntry struct {
		sortKey                time.Time
		runState, runTime, err string
	}
	best := map[string]bestEntry{}

	for _, row := range histRes.Rows {
		if scIdx >= 0 && scIdx < len(row) && !strings.EqualFold(snowflake.Cell(row, scIdx), schema) {
			continue
		}
		upper := strings.ToUpper(snowflake.Cell(row, tnIdx))
		if _, ok := nameMap[upper]; !ok {
			continue
		}

		sortKey := cellTime(row, ctIdx)
		if sortKey.IsZero() {
			sortKey = cellTime(row, qsIdx)
		}

		prev, hasPrev := best[upper]
		if !hasPrev || (!sortKey.IsZero() && sortKey.After(prev.sortKey)) {
			best[upper] = bestEntry{
				sortKey:  sortKey,
				runState: snowflake.Cell(row, rsIdx),
				runTime:  cellTimeUTC(row, ctIdx),
				err:      snowflake.Cell(row, exIdx),
			}
		}
	}

	for upper, e := range best {
		if idx, ok := nameMap[upper]; ok {
			rows[idx].LastRunState = e.runState
			rows[idx].LastRunTime = e.runTime
			rows[idx].ErrorMsg = e.err
		}
	}

	return StatusesResult{Rows: rows}, nil
}
