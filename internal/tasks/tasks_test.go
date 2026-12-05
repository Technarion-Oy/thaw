package tasks

import (
	"strings"
	"testing"

	"thaw/internal/snowflake"
)

func TestFormatPredecessor(t *testing.T) {
	cases := []struct {
		name string
		pred string
		want string
	}{
		{"empty", "", ""},
		{"bare single task", "TASK_A", `"DB"."SCH"."TASK_A"`},
		{"quoted single task", `"TASK_A"`, `"DB"."SCH"."TASK_A"`},
		{"bare qualified", "OTHER_DB.OTHER_SCH.TASK_A", `"OTHER_DB"."OTHER_SCH"."TASK_A"`},
		{"quoted qualified", `"OTHER_DB"."OTHER_SCH"."TASK_A"`, `"OTHER_DB"."OTHER_SCH"."TASK_A"`},
		{"quoted segments with literal dots", `"MY.DB"."MY.SCH"."MY.TASK"`, `"MY.DB"."MY.SCH"."MY.TASK"`},
		{"quoted segment with embedded quote", `"DB"."SCH"."my""task"`, `"DB"."SCH"."my""task"`},
		{"unquoted dotted with hyphen in leaf", "DB.SCH.my-task", `"DB"."SCH"."my-task"`},
		{"unquoted dotted with space in leaf", "DB.SCH.my task", `"DB"."SCH"."my task"`},
		{"unquoted dotted with leading digit in leaf", "DB.SCH.1TASK", `"DB"."SCH"."1TASK"`},
		{"unquoted dotted with non-ascii in leaf", "DB.SCH.TÄSK", `"DB"."SCH"."TÄSK"`},
		{"unquoted dotted with hyphen in db", "my-db.SCH.TASK", `"my-db"."SCH"."TASK"`},
		{"unquoted task name with spaces", "my task", `"DB"."SCH"."my task"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := formatPredecessor("DB", "SCH", c.pred); got != c.want {
				t.Errorf("formatPredecessor(%q) = %q, want %q", c.pred, got, c.want)
			}
		})
	}
}

func TestBuildTaskChildren(t *testing.T) {
	res := &snowflake.QueryResult{
		Columns: []string{"name", "predecessors"},
		Rows: [][]any{
			{"ROOT", "[]"},
			{"CHILD_A", `["MY.DB"."SCH"."ROOT"]`},
			{"CHILD_B", `["MY.DB"."SCH"."ROOT","MY.DB"."SCH"."TASK,1"]`},
			{"TASK,1", `["MY.DB"."SCH"."CHILD_A"]`},
			{"SLICE_CHILD", []any{`"DB"."SCH"."ROOT"`}},
		},
	}
	children, taskNames, ok := buildTaskChildren(res)
	if !ok {
		t.Fatal("expected hasNameCol=true")
	}
	if taskNames["TASK,1"] != "TASK,1" {
		t.Errorf("expected TASK,1 in taskNames, got %v", taskNames)
	}
	if got := strings.Join(children["ROOT"], "|"); got != "CHILD_A|CHILD_B|SLICE_CHILD" {
		t.Errorf("children[ROOT] = %q, want CHILD_A|CHILD_B|SLICE_CHILD", got)
	}
	if got := strings.Join(children["TASK,1"], "|"); got != "CHILD_B" {
		t.Errorf("children[TASK,1] = %q, want CHILD_B", got)
	}
}

func TestParsePredecessorRefs(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"empty", "", nil},
		{"empty brackets", "[]", nil},
		{"nil string", "<nil>", nil},
		{"null string", "null", nil},
		{"single unqualified", `"TASK_A"`, []string{"TASK_A"}},
		{"single qualified", `"DB"."SCH"."TASK_A"`, []string{"TASK_A"}},
		{"multiple qualified", `["DB"."SCH"."TASK_A","DB"."SCH"."TASK_B"]`, []string{"TASK_A", "TASK_B"}},
		{"dotted names", `[DB.SCH.TASK_A]`, []string{"TASK_A"}},
		{"JSON array single", `["DB.SCH.TASK_A"]`, []string{"TASK_A"}},
		{"JSON array multiple", `["DB.SCH.TASK_A","DB.SCH.TASK_B"]`, []string{"TASK_A", "TASK_B"}},
		{"JSON array with escaped quoted dots and commas", `["\"MY.DB\".\"SCH\".\"TASK,A\"","\"DB\".\"SCH\".\"TASK.B\""]`, []string{"TASK,A", "TASK.B"}},
		{"JSON array unquoted dotted hyphen", `["DB.SCH.my-task"]`, []string{"MY-TASK"}},
		{"JSON array unquoted dotted space", `["DB.SCH.my task"]`, []string{"MY TASK"}},
		{"JSON array unquoted dotted leading digit", `["DB.SCH.1TASK"]`, []string{"1TASK"}},
		{"JSON array unquoted dotted non-ascii", `["DB.SCH.TÄSK"]`, []string{"TÄSK"}},
		{"JSON array unquoted dotted hyphen in db", `["my-db.SCH.TASK"]`, []string{"TASK"}},
		{"snowflake quoted with comma and dot", `["MY.DB"."SCH"."TASK,A","DB"."SCH"."TASK.B"]`, []string{"TASK,A", "TASK.B"}},
		{"snowflake quoted with doubled quote", `["DB"."SCH"."my""task"]`, []string{`MY"TASK`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parsePredecessorRefs(c.in)
			if len(got) != len(c.want) {
				t.Fatalf("parsePredecessorRefs(%q) = %v (len %d), want %v (len %d)", c.in, got, len(got), c.want, len(c.want))
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("parsePredecessorRefs(%q)[%d] = %q, want %q", c.in, i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestGetTopologicalOrder(t *testing.T) {
	t.Run("simple chain Root→A→B", func(t *testing.T) {
		rows := []StatusRow{
			{Name: "ROOT", Predecessors: ""},
			{Name: "A", Predecessors: `["DB"."SCH"."ROOT"]`},
			{Name: "B", Predecessors: `["DB"."SCH"."A"]`},
		}
		result := GetTopologicalOrder(rows, "ROOT")

		if len(result.TopoOrder) != 3 {
			t.Fatalf("expected 3 tasks in topoOrder, got %d: %v", len(result.TopoOrder), result.TopoOrder)
		}
		// ROOT must come first, A before B.
		indexOf := func(name string) int {
			for i, n := range result.TopoOrder {
				if n == name {
					return i
				}
			}
			return -1
		}
		if indexOf("ROOT") != 0 {
			t.Errorf("ROOT should be first, got index %d in %v", indexOf("ROOT"), result.TopoOrder)
		}
		if indexOf("A") >= indexOf("B") {
			t.Errorf("A should come before B: %v", result.TopoOrder)
		}
		if len(result.FinalizerNames) != 0 {
			t.Errorf("expected no finalizers, got %v", result.FinalizerNames)
		}
	})

	t.Run("JSON dotted predecessors", func(t *testing.T) {
		// Predecessors in valid JSON format with dotted FQNs — the format
		// documented in taskHierarchy.ts: ["DB.SCHEMA.TASK1"]
		rows := []StatusRow{
			{Name: "ROOT", Predecessors: ""},
			{Name: "A", Predecessors: `["DB.SCH.ROOT"]`},
			{Name: "B", Predecessors: `["DB.SCH.A"]`},
		}
		result := GetTopologicalOrder(rows, "ROOT")

		if len(result.TopoOrder) != 3 {
			t.Fatalf("expected 3 tasks in topoOrder, got %d: %v", len(result.TopoOrder), result.TopoOrder)
		}
	})

	t.Run("diamond dependency", func(t *testing.T) {
		// ROOT → A → C
		// ROOT → B → C
		rows := []StatusRow{
			{Name: "ROOT", Predecessors: ""},
			{Name: "A", Predecessors: `["DB"."SCH"."ROOT"]`},
			{Name: "B", Predecessors: `["DB"."SCH"."ROOT"]`},
			{Name: "C", Predecessors: `["DB"."SCH"."A","DB"."SCH"."B"]`},
		}
		result := GetTopologicalOrder(rows, "ROOT")

		if len(result.TopoOrder) != 4 {
			t.Fatalf("expected 4 tasks, got %d: %v", len(result.TopoOrder), result.TopoOrder)
		}
		indexOf := func(name string) int {
			for i, n := range result.TopoOrder {
				if n == name {
					return i
				}
			}
			return -1
		}
		if indexOf("ROOT") != 0 {
			t.Errorf("ROOT should be first: %v", result.TopoOrder)
		}
		if indexOf("A") >= indexOf("C") {
			t.Errorf("A should come before C: %v", result.TopoOrder)
		}
		if indexOf("B") >= indexOf("C") {
			t.Errorf("B should come before C: %v", result.TopoOrder)
		}
		// With deterministic sorting, equal-degree siblings should be alphabetical.
		if indexOf("A") >= indexOf("B") {
			t.Errorf("A should come before B (deterministic sort): %v", result.TopoOrder)
		}
	})

	t.Run("deterministic ordering is stable across runs", func(t *testing.T) {
		// Run the same diamond graph multiple times and verify identical output.
		rows := []StatusRow{
			{Name: "ROOT", Predecessors: ""},
			{Name: "Z_TASK", Predecessors: `["DB"."SCH"."ROOT"]`},
			{Name: "A_TASK", Predecessors: `["DB"."SCH"."ROOT"]`},
			{Name: "M_TASK", Predecessors: `["DB"."SCH"."ROOT"]`},
			{Name: "LEAF", Predecessors: `["DB"."SCH"."Z_TASK","DB"."SCH"."A_TASK","DB"."SCH"."M_TASK"]`},
		}
		expected := []string{"ROOT", "A_TASK", "M_TASK", "Z_TASK", "LEAF"}
		for i := 0; i < 20; i++ {
			result := GetTopologicalOrder(rows, "ROOT")
			for j, name := range result.TopoOrder {
				if name != expected[j] {
					t.Fatalf("run %d: expected %v, got %v", i, expected, result.TopoOrder)
				}
			}
		}
	})

	t.Run("with finalizer", func(t *testing.T) {
		rows := []StatusRow{
			{Name: "ROOT", Predecessors: ""},
			{Name: "A", Predecessors: `["DB"."SCH"."ROOT"]`},
			{Name: "FIN", Predecessors: "", Finalize: `"DB"."SCH"."ROOT"`},
		}
		result := GetTopologicalOrder(rows, "ROOT")

		if len(result.TopoOrder) != 2 {
			t.Fatalf("expected 2 tasks in topoOrder (ROOT, A), got %d: %v", len(result.TopoOrder), result.TopoOrder)
		}
		if len(result.FinalizerNames) != 1 || result.FinalizerNames[0] != "FIN" {
			t.Errorf("expected finalizerNames=[FIN], got %v", result.FinalizerNames)
		}
		// Suspend: ROOT, A, FIN
		if len(result.SuspendOrder) != 3 {
			t.Fatalf("expected 3 in suspendOrder, got %d: %v", len(result.SuspendOrder), result.SuspendOrder)
		}
		if result.SuspendOrder[len(result.SuspendOrder)-1] != "FIN" {
			t.Errorf("FIN should be last in suspendOrder: %v", result.SuspendOrder)
		}
		// Resume: A, FIN, ROOT
		if len(result.ResumeOrder) != 3 {
			t.Fatalf("expected 3 in resumeOrder, got %d: %v", len(result.ResumeOrder), result.ResumeOrder)
		}
		if result.ResumeOrder[len(result.ResumeOrder)-1] != "ROOT" {
			t.Errorf("ROOT should be last in resumeOrder: %v", result.ResumeOrder)
		}
	})

	t.Run("finalizer with quoted dotted root name", func(t *testing.T) {
		rows := []StatusRow{
			{Name: "MY.ROOT", Predecessors: ""},
			{Name: "FIN", Predecessors: "", Finalize: `"MY.DB"."SCH"."MY.ROOT"`},
		}
		result := GetTopologicalOrder(rows, "MY.ROOT")
		if len(result.FinalizerNames) != 1 || result.FinalizerNames[0] != "FIN" {
			t.Errorf("expected finalizerNames=[FIN], got %v", result.FinalizerNames)
		}
	})

	t.Run("single task graph", func(t *testing.T) {
		rows := []StatusRow{
			{Name: "SOLO", Predecessors: ""},
		}
		result := GetTopologicalOrder(rows, "SOLO")

		if len(result.TopoOrder) != 1 || result.TopoOrder[0] != "SOLO" {
			t.Errorf("expected topoOrder=[SOLO], got %v", result.TopoOrder)
		}
		if len(result.ResumeOrder) != 1 || result.ResumeOrder[0] != "SOLO" {
			t.Errorf("expected resumeOrder=[SOLO], got %v", result.ResumeOrder)
		}
	})

	t.Run("missing root returns empty", func(t *testing.T) {
		rows := []StatusRow{
			{Name: "A", Predecessors: ""},
		}
		result := GetTopologicalOrder(rows, "NONEXISTENT")

		if len(result.TopoOrder) != 0 {
			t.Errorf("expected empty topoOrder, got %v", result.TopoOrder)
		}
		if len(result.SuspendOrder) != 0 {
			t.Errorf("expected empty suspendOrder, got %v", result.SuspendOrder)
		}
	})

	t.Run("case insensitive root lookup", func(t *testing.T) {
		rows := []StatusRow{
			{Name: "MyTask", Predecessors: ""},
			{Name: "Child", Predecessors: `["DB"."SCH"."MyTask"]`},
		}
		result := GetTopologicalOrder(rows, "mytask")

		if len(result.TopoOrder) != 2 {
			t.Fatalf("expected 2 tasks, got %d: %v", len(result.TopoOrder), result.TopoOrder)
		}
		// Should preserve original casing.
		if result.TopoOrder[0] != "MyTask" {
			t.Errorf("expected original casing MyTask, got %s", result.TopoOrder[0])
		}
	})

	t.Run("complex DAG with multiple predecessors", func(t *testing.T) {
		// ROOT → A → C → E
		// ROOT → B → D → E
		// A → D (cross-link)
		rows := []StatusRow{
			{Name: "ROOT", Predecessors: ""},
			{Name: "A", Predecessors: `["DB"."SCH"."ROOT"]`},
			{Name: "B", Predecessors: `["DB"."SCH"."ROOT"]`},
			{Name: "C", Predecessors: `["DB"."SCH"."A"]`},
			{Name: "D", Predecessors: `["DB"."SCH"."B","DB"."SCH"."A"]`},
			{Name: "E", Predecessors: `["DB"."SCH"."C","DB"."SCH"."D"]`},
		}
		result := GetTopologicalOrder(rows, "ROOT")

		if len(result.TopoOrder) != 6 {
			t.Fatalf("expected 6 tasks, got %d: %v", len(result.TopoOrder), result.TopoOrder)
		}

		indexOf := func(name string) int {
			for i, n := range result.TopoOrder {
				if n == name {
					return i
				}
			}
			return -1
		}

		// Check all dependency constraints.
		deps := map[string][]string{
			"A": {"ROOT"},
			"B": {"ROOT"},
			"C": {"A"},
			"D": {"B", "A"},
			"E": {"C", "D"},
		}
		for task, preds := range deps {
			for _, pred := range preds {
				if indexOf(pred) >= indexOf(task) {
					t.Errorf("%s (idx %d) should come before %s (idx %d): %v",
						pred, indexOf(pred), task, indexOf(task), result.TopoOrder)
				}
			}
		}
	})
}

func TestBuildGraphDDL(t *testing.T) {
	t.Run("without suspend/resume", func(t *testing.T) {
		order := TopologicalOrder{
			TopoOrder:      []string{"ROOT", "A", "B"},
			FinalizerNames: []string{},
			SuspendOrder:   []string{"ROOT", "A", "B"},
			ResumeOrder:    []string{"B", "A", "ROOT"},
		}
		ddlByName := map[string]string{
			"ROOT": "CREATE TASK ROOT ...",
			"A":    "CREATE TASK A ...",
			"B":    "CREATE TASK B ...",
		}
		result := BuildGraphDDL(order, ddlByName, "DB", "SCH", false)

		if result.TaskCount != 3 {
			t.Errorf("expected 3 tasks, got %d", result.TaskCount)
		}
		if len(result.FailedTasks) != 0 {
			t.Errorf("expected no failed tasks, got %v", result.FailedTasks)
		}
		expected := "CREATE TASK ROOT ...\n\nCREATE TASK A ...\n\nCREATE TASK B ..."
		if result.DDL != expected {
			t.Errorf("DDL mismatch:\ngot:  %q\nwant: %q", result.DDL, expected)
		}
	})

	t.Run("with suspend/resume", func(t *testing.T) {
		order := TopologicalOrder{
			TopoOrder:      []string{"ROOT", "A"},
			FinalizerNames: []string{},
			SuspendOrder:   []string{"ROOT", "A"},
			ResumeOrder:    []string{"A", "ROOT"},
		}
		ddlByName := map[string]string{
			"ROOT": "CREATE TASK ROOT ...",
			"A":    "CREATE TASK A ...",
		}
		result := BuildGraphDDL(order, ddlByName, "DB", "SCH", true)

		if result.TaskCount != 2 {
			t.Errorf("expected 2 tasks, got %d", result.TaskCount)
		}
		// Check that suspend lines come before create lines, and resume lines come after.
		if !strings.Contains(result.DDL, "-- Suspend all tasks (root first)") {
			t.Error("missing suspend header")
		}
		if !strings.Contains(result.DDL, `ALTER TASK IF EXISTS "DB"."SCH"."ROOT" SUSPEND;`) {
			t.Error("missing suspend for ROOT")
		}
		if !strings.Contains(result.DDL, `ALTER TASK IF EXISTS "DB"."SCH"."A" SUSPEND;`) {
			t.Error("missing suspend for A")
		}
		if !strings.Contains(result.DDL, "-- Create / replace tasks (topological order)") {
			t.Error("missing create header")
		}
		if !strings.Contains(result.DDL, "-- Resume all tasks (leaves first, root last)") {
			t.Error("missing resume header")
		}
		if !strings.Contains(result.DDL, `ALTER TASK IF EXISTS "DB"."SCH"."A" RESUME;`) {
			t.Error("missing resume for A")
		}
		if !strings.Contains(result.DDL, `ALTER TASK IF EXISTS "DB"."SCH"."ROOT" RESUME;`) {
			t.Error("missing resume for ROOT")
		}
		// Resume order: A before ROOT.
		aResumeIdx := strings.Index(result.DDL, `"A" RESUME;`)
		rootResumeIdx := strings.Index(result.DDL, `"ROOT" RESUME;`)
		if aResumeIdx >= rootResumeIdx {
			t.Errorf("A should be resumed before ROOT")
		}
	})

	t.Run("partial DDL failure", func(t *testing.T) {
		order := TopologicalOrder{
			TopoOrder:      []string{"ROOT", "A", "B"},
			FinalizerNames: []string{},
			SuspendOrder:   []string{"ROOT", "A", "B"},
			ResumeOrder:    []string{"B", "A", "ROOT"},
		}
		ddlByName := map[string]string{
			"ROOT": "CREATE TASK ROOT ...",
			// A is missing — simulates a DDL fetch failure.
			"B": "CREATE TASK B ...",
		}
		result := BuildGraphDDL(order, ddlByName, "DB", "SCH", false)

		if result.TaskCount != 2 {
			t.Errorf("expected 2 succeeded, got %d", result.TaskCount)
		}
		if len(result.FailedTasks) != 1 || result.FailedTasks[0] != "A" {
			t.Errorf("expected failedTasks=[A], got %v", result.FailedTasks)
		}
	})

	t.Run("all DDL failed returns empty", func(t *testing.T) {
		order := TopologicalOrder{
			TopoOrder:      []string{"ROOT"},
			FinalizerNames: []string{},
			SuspendOrder:   []string{"ROOT"},
			ResumeOrder:    []string{"ROOT"},
		}
		ddlByName := map[string]string{}
		result := BuildGraphDDL(order, ddlByName, "DB", "SCH", false)

		if result.TaskCount != 0 {
			t.Errorf("expected 0 tasks, got %d", result.TaskCount)
		}
		if result.DDL != "" {
			t.Errorf("expected empty DDL, got %q", result.DDL)
		}
	})

	t.Run("with finalizer in suspend/resume", func(t *testing.T) {
		order := TopologicalOrder{
			TopoOrder:      []string{"ROOT", "A"},
			FinalizerNames: []string{"FIN"},
			SuspendOrder:   []string{"ROOT", "A", "FIN"},
			ResumeOrder:    []string{"A", "FIN", "ROOT"},
		}
		ddlByName := map[string]string{
			"ROOT": "CREATE TASK ROOT ...",
			"A":    "CREATE TASK A ...",
			"FIN":  "CREATE TASK FIN ...",
		}
		result := BuildGraphDDL(order, ddlByName, "DB", "SCH", true)

		if result.TaskCount != 3 {
			t.Errorf("expected 3 tasks, got %d", result.TaskCount)
		}
		// FIN should be last in suspend, and between A and ROOT in resume.
		finSuspendIdx := strings.Index(result.DDL, `"FIN" SUSPEND;`)
		aSuspendIdx := strings.Index(result.DDL, `"A" SUSPEND;`)
		if finSuspendIdx <= aSuspendIdx {
			t.Error("FIN should be suspended after A")
		}
		aResumeIdx := strings.Index(result.DDL, `"A" RESUME;`)
		finResumeIdx := strings.Index(result.DDL, `"FIN" RESUME;`)
		rootResumeIdx := strings.Index(result.DDL, `"ROOT" RESUME;`)
		if aResumeIdx >= finResumeIdx || finResumeIdx >= rootResumeIdx {
			t.Errorf("resume order should be A, FIN, ROOT")
		}
	})
}
