package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

var nodeTypes = map[string]bool{
	"start": true, "send_email": true, "ai_generate": true, "wait": true, "check_reply": true,
	"condition": true, "change_status": true, "add_tag": true, "notify": true,
	"manual_approval": true, "end": true,
}

type WorkflowInput struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Status      string         `json:"status"`
	Nodes       []WorkflowNode `json:"nodes"`
	Edges       []WorkflowEdge `json:"edges"`
}

func (s *Store) Workflows(ctx context.Context) ([]Workflow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,name,COALESCE(description,''),status,current_version,created_at,updated_at
		FROM workflows WHERE status <> 'archived' ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Workflow, 0)
	for rows.Next() {
		var w Workflow
		if err := rows.Scan(&w.ID, &w.Name, &w.Description, &w.Status, &w.CurrentVersion, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) Workflow(ctx context.Context, id int64) (*Workflow, error) {
	var w Workflow
	err := s.DB.QueryRowContext(ctx, `SELECT id,name,COALESCE(description,''),status,current_version,created_at,updated_at
		FROM workflows WHERE id=?`, id).Scan(&w.ID, &w.Name, &w.Description, &w.Status, &w.CurrentVersion, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if w.Nodes, err = s.workflowNodes(ctx, id); err != nil {
		return nil, err
	}
	if w.Edges, err = s.workflowEdges(ctx, id); err != nil {
		return nil, err
	}
	return &w, nil
}

func (s *Store) workflowNodes(ctx context.Context, workflowID int64) ([]WorkflowNode, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,node_key,node_type,config_json,position_x,position_y
		FROM workflow_nodes WHERE workflow_id=? ORDER BY id`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]WorkflowNode, 0)
	for rows.Next() {
		var n WorkflowNode
		if err := rows.Scan(&n.ID, &n.Key, &n.Type, &n.ConfigJSON, &n.X, &n.Y); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) workflowEdges(ctx context.Context, workflowID int64) ([]WorkflowEdge, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,edge_key,source_key,target_key,condition_json
		FROM workflow_edges WHERE workflow_id=? ORDER BY id`, workflowID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]WorkflowEdge, 0)
	for rows.Next() {
		var e WorkflowEdge
		if err := rows.Scan(&e.ID, &e.Key, &e.Source, &e.Target, &e.ConditionJSON); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CreateWorkflow(ctx context.Context, in WorkflowInput) (*Workflow, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, fmt.Errorf("%w: workflow name is required", ErrInvalid)
	}
	if len(in.Nodes) == 0 {
		in.Nodes = []WorkflowNode{{Key: "start", Type: "start", ConfigJSON: "{}"}, {Key: "end", Type: "end", ConfigJSON: "{}"}}
		in.Edges = []WorkflowEdge{{Key: "e1", Source: "start", Target: "end", ConditionJSON: "{}"}}
	}
	if err := ValidateWorkflow(in.Nodes, in.Edges); err != nil {
		return nil, err
	}
	if in.Status == "" {
		in.Status = "draft"
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO workflows(name,description,status,current_version) VALUES(?,?,?,1)`,
		CleanString(in.Name, 160), CleanString(in.Description, 2000), in.Status)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if err := s.saveWorkflowGraph(ctx, tx, id, in.Nodes, in.Edges); err != nil {
		return nil, err
	}
	snapshot, _ := json.Marshal(map[string]any{"nodes": in.Nodes, "edges": in.Edges})
	if _, err := tx.ExecContext(ctx, `INSERT INTO workflow_versions(workflow_id,version,snapshot_json) VALUES(?,1,?)`, id, string(snapshot)); err != nil {
		return nil, err
	}
	auditTx(ctx, tx, "workflow.created", "workflow", id, "{}")
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Workflow(ctx, id)
}

func (s *Store) UpdateWorkflow(ctx context.Context, id int64, in WorkflowInput) (*Workflow, error) {
	current, err := s.Workflow(ctx, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = current.Name
	}
	if in.Status == "" {
		in.Status = current.Status
	}
	if err := ValidateWorkflow(in.Nodes, in.Edges); err != nil {
		return nil, err
	}
	next := current.CurrentVersion + 1
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE workflows SET name=?,description=?,status=?,current_version=?,
		updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`,
		CleanString(in.Name, 160), CleanString(in.Description, 2000), in.Status, next, id); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM workflow_edges WHERE workflow_id=?`, id); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM workflow_nodes WHERE workflow_id=?`, id); err != nil {
		return nil, err
	}
	if err := s.saveWorkflowGraph(ctx, tx, id, in.Nodes, in.Edges); err != nil {
		return nil, err
	}
	snapshot, _ := json.Marshal(map[string]any{"nodes": in.Nodes, "edges": in.Edges, "version": next})
	if _, err := tx.ExecContext(ctx, `INSERT INTO workflow_versions(workflow_id,version,snapshot_json) VALUES(?,?,?)`, id, next, string(snapshot)); err != nil {
		return nil, err
	}
	auditTx(ctx, tx, "workflow.updated", "workflow", id, fmt.Sprintf(`{"version":%d}`, next))
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Workflow(ctx, id)
}

func (s *Store) saveWorkflowGraph(ctx context.Context, tx *sql.Tx, workflowID int64, nodes []WorkflowNode, edges []WorkflowEdge) error {
	for _, node := range nodes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO workflow_nodes(workflow_id,node_key,node_type,config_json,position_x,position_y)
			VALUES(?,?,?,?,?,?)`, workflowID, node.Key, node.Type, ensureSecureJSON(node.ConfigJSON), node.X, node.Y); err != nil {
			return err
		}
	}
	for _, edge := range edges {
		if _, err := tx.ExecContext(ctx, `INSERT INTO workflow_edges(workflow_id,edge_key,source_key,target_key,condition_json)
			VALUES(?,?,?,?,?)`, workflowID, edge.Key, edge.Source, edge.Target, ensureSecureJSON(edge.ConditionJSON)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) DeleteWorkflow(ctx context.Context, id int64) error {
	var used int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM campaigns WHERE workflow_id=? AND status IN ('running','scheduled','waiting','paused')`, id).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return fmt.Errorf("%w: workflow используется активной кампанией", ErrConflict)
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE workflows SET status='archived',updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, id)
	return err
}

func ValidateWorkflow(nodes []WorkflowNode, edges []WorkflowEdge) error {
	if len(nodes) == 0 {
		return fmt.Errorf("%w: workflow must contain nodes", ErrInvalid)
	}
	byKey := map[string]WorkflowNode{}
	starts := 0
	ends := 0
	for _, node := range nodes {
		if node.Key == "" {
			return fmt.Errorf("%w: node key is required", ErrInvalid)
		}
		if !nodeTypes[node.Type] {
			return fmt.Errorf("%w: unsupported node type %s", ErrInvalid, node.Type)
		}
		if _, exists := byKey[node.Key]; exists {
			return fmt.Errorf("%w: duplicate node key %s", ErrInvalid, node.Key)
		}
		byKey[node.Key] = node
		if node.Type == "start" {
			starts++
		}
		if node.Type == "end" {
			ends++
		}
	}
	if starts != 1 {
		return fmt.Errorf("%w: workflow must contain exactly one start node", ErrInvalid)
	}
	if ends == 0 {
		return fmt.Errorf("%w: workflow must contain an end node", ErrInvalid)
	}
	outgoing := map[string][]WorkflowEdge{}
	indegree := map[string]int{}
	for _, edge := range edges {
		if _, ok := byKey[edge.Source]; !ok {
			return fmt.Errorf("%w: edge source %s does not exist", ErrInvalid, edge.Source)
		}
		if _, ok := byKey[edge.Target]; !ok {
			return fmt.Errorf("%w: edge target %s does not exist", ErrInvalid, edge.Target)
		}
		if byKey[edge.Source].Type == "end" {
			return fmt.Errorf("%w: end node cannot have outgoing edges", ErrInvalid)
		}
		outgoing[edge.Source] = append(outgoing[edge.Source], edge)
		indegree[edge.Target]++
	}
	var startKey string
	for key, node := range byKey {
		if node.Type == "start" {
			startKey = key
			if len(outgoing[key]) != 1 {
				return fmt.Errorf("%w: start node must have exactly one outgoing edge", ErrInvalid)
			}
		}
		if node.Type != "end" && len(outgoing[key]) == 0 {
			return fmt.Errorf("%w: node %s has no outgoing edge", ErrInvalid, key)
		}
	}
	// Kahn's algorithm also rejects loops, which are unsafe for automated
	// outreach because they can create an unbounded number of messages.
	queue := []string{}
	for key, node := range byKey {
		if indegree[key] == 0 {
			queue = append(queue, key)
		}
		_ = node
	}
	visited := 0
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		visited++
		for _, edge := range outgoing[key] {
			indegree[edge.Target]--
			if indegree[edge.Target] == 0 {
				queue = append(queue, edge.Target)
			}
		}
	}
	if visited != len(byKey) {
		return fmt.Errorf("%w: workflow contains a cycle", ErrInvalid)
	}
	reachable := map[string]bool{}
	var walk func(string)
	walk = func(key string) {
		if reachable[key] {
			return
		}
		reachable[key] = true
		for _, edge := range outgoing[key] {
			walk(edge.Target)
		}
	}
	walk(startKey)
	if len(reachable) != len(byKey) {
		return fmt.Errorf("%w: all nodes must be reachable from start", ErrInvalid)
	}
	return nil
}

type WorkflowSnapshotData struct {
	Version int            `json:"version"`
	Nodes   []WorkflowNode `json:"nodes"`
	Edges   []WorkflowEdge `json:"edges"`
}

func (s *Store) WorkflowSnapshot(ctx context.Context, id int64, version int) (*WorkflowSnapshotData, error) {
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT snapshot_json FROM workflow_versions WHERE workflow_id=? AND version=?`, id, version).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var snap WorkflowSnapshotData
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return nil, err
	}
	snap.Version = version
	return &snap, nil
}

func NextNode(nodes []WorkflowNode, edges []WorkflowEdge, current, branch string) (string, bool) {
	byKey := map[string]WorkflowNode{}
	for _, node := range nodes {
		byKey[node.Key] = node
	}
	var fallback string
	for _, edge := range edges {
		if edge.Source != current {
			continue
		}
		if branch != "" {
			var condition struct {
				Branch string `json:"branch"`
			}
			_ = json.Unmarshal([]byte(edge.ConditionJSON), &condition)
			if condition.Branch == branch {
				return edge.Target, true
			}
			continue
		}
		if fallback == "" {
			fallback = edge.Target
		}
	}
	if branch == "" && fallback != "" {
		return fallback, true
	}
	return "", false
}

func StartNode(nodes []WorkflowNode) (WorkflowNode, bool) {
	for _, node := range nodes {
		if node.Type == "start" {
			return node, true
		}
	}
	return WorkflowNode{}, false
}
