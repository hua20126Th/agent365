package qdrant

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
)

type Point struct {
	ID      uint64         `json:"id"`
	Vector  []float64      `json:"vector"`
	Payload map[string]any `json:"payload,omitempty"`
}

type SearchRequest struct {
	Vector         []float64      `json:"vector"`
	Limit          uint64         `json:"limit"`
	Filter         map[string]any `json:"filter,omitempty"`
	ScoreThreshold *float64       `json:"score_threshold,omitempty"`
	WithPayload    bool           `json:"with_payload"`
}

type ScoredPoint struct {
	ID      json.RawMessage `json:"id"`
	Score   float64         `json:"score"`
	Payload map[string]any  `json:"payload"`
}

type SearchResponse struct {
	Points []ScoredPoint `json:"points"`
}

func (c *Client) validateVector(vector []float64) error {
	if len(vector) != c.vectorSize {
		return fmt.Errorf(
			"vector dimension mismatch: expected=%d, actual=%d",
			c.vectorSize,
			len(vector),
		)
	}

	for i, value := range vector {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("vector contains invalid number at index %d", i)
		}
	}

	return nil
}

func (c *Client) UpsertPoints(
	ctx context.Context,
	points []Point,
) error {
	if len(points) == 0 {
		return fmt.Errorf("qdrant points cannot be empty")
	}

	for i, point := range points {
		if point.ID == 0 {
			return fmt.Errorf("point ID cannot be zero at index %d", i)
		}
		if err := c.validateVector(point.Vector); err != nil {
			return fmt.Errorf("invalid point %d: %w", point.ID, err)
		}
	}

	body := map[string]any{
		"points": points,
	}

	path := c.collectionPath() +
		"/points?wait=true"

	_, err := c.request(
		ctx,
		http.MethodPut,
		path,
		body,
	)
	if err != nil {
		return fmt.Errorf("upsert qdrant points: %w", err)
	}

	return nil
}

func (c *Client) DeletePoints(
	ctx context.Context,
	ids []uint64,
) error {
	if len(ids) == 0 {
		return nil
	}

	for _, id := range ids {
		if id == 0 {
			return fmt.Errorf("point ID cannot be zero")
		}
	}

	body := map[string]any{
		"points": ids,
	}

	path := c.collectionPath() +
		"/points/delete?wait=true"

	_, err := c.request(
		ctx,
		http.MethodPost,
		path,
		body,
	)
	if err != nil {
		return fmt.Errorf("delete qdrant points: %w", err)
	}

	return nil
}

func (c *Client) Search(
	ctx context.Context,
	req SearchRequest,
) ([]ScoredPoint, error) {
	if err := c.validateVector(req.Vector); err != nil {
		return nil, err
	}

	if req.Limit == 0 {
		req.Limit = 5
	}
	if req.Limit > 1000 {
		return nil, fmt.Errorf("search limit cannot exceed 1000")
	}

	if req.ScoreThreshold != nil &&
		(math.IsNaN(*req.ScoreThreshold) ||
			math.IsInf(*req.ScoreThreshold, 0)) {
		return nil, fmt.Errorf("invalid score threshold")
	}

	body := map[string]any{
		"query":        req.Vector,
		"limit":        req.Limit,
		"with_payload": req.WithPayload,
	}

	if req.Filter != nil {
		body["filter"] = req.Filter
	}

	if req.ScoreThreshold != nil {
		body["score_threshold"] = *req.ScoreThreshold
	}

	path := c.collectionPath() + "/points/query"

	data, err := c.request(
		ctx,
		http.MethodPost,
		path,
		body,
	)
	if err != nil {
		return nil, fmt.Errorf("query qdrant points: %w", err)
	}

	var result struct {
		Result struct {
			Points []ScoredPoint `json:"points"`
		} `json:"result"`
	}

	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf(
			"decode qdrant query response: %w",
			err,
		)
	}

	return result.Result.Points, nil
}

// PointID 将 Qdrant 返回的数字 ID 转换成 uint64。
// 目前 Agent 365 使用 MySQL 自增 ID 作为 Point ID。
func (p ScoredPoint) PointID() (uint64, error) {
	var id uint64

	if err := json.Unmarshal(p.ID, &id); err == nil {
		return id, nil
	}

	var text string
	if err := json.Unmarshal(p.ID, &text); err == nil {
		parsed, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid point ID: %w", err)
		}
		return parsed, nil
	}

	return 0, fmt.Errorf("unsupported qdrant point ID: %s", string(p.ID))
}

// GetPoints 根据 ID 批量获取向量点及 Payload。
func (c *Client) GetPoints(
	ctx context.Context,
	ids []uint64,
) ([]ScoredPoint, error) {
	if len(ids) == 0 {
		return []ScoredPoint{}, nil
	}

	for _, id := range ids {
		if id == 0 {
			return nil, fmt.Errorf("point ID cannot be zero")
		}
	}

	body := map[string]any{
		"ids":          ids,
		"with_payload": true,
		"with_vector":  false,
	}

	path := c.collectionPath() +
		"/points?ids=" + url.QueryEscape(joinIDs(ids))

	data, err := c.request(
		ctx,
		http.MethodGet,
		path,
		nil,
	)
	if err == nil {
		var result struct {
			Result []ScoredPoint `json:"result"`
		}
		if decodeErr := json.Unmarshal(data, &result); decodeErr == nil {
			return result.Result, nil
		}
	}

	// 使用 POST /points 兼容不同版本的参数处理方式。
	data, err = c.request(
		ctx,
		http.MethodPost,
		c.collectionPath()+"/points",
		body,
	)
	if err != nil {
		return nil, fmt.Errorf("get qdrant points: %w", err)
	}

	var result struct {
		Result []ScoredPoint `json:"result"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("decode qdrant points: %w", err)
	}

	return result.Result, nil
}

func joinIDs(ids []uint64) string {
	result := ""
	for i, id := range ids {
		if i > 0 {
			result += ","
		}
		result += strconv.FormatUint(id, 10)
	}
	return result
}
