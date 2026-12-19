
package qdrant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

type CollectionInfo struct {
	Status              string `json:"status"`
	OptimizerStatus     any    `json:"optimizer_status"`
	IndexedVectorsCount uint64 `json:"indexed_vectors_count"`
	PointsCount         uint64 `json:"points_count"`
	Config              struct {
		Params struct {
			Vectors VectorConfig `json:"vectors"`
		} `json:"params"`
	} `json:"config"`
}

type VectorConfig struct {
	Size     int    `json:"size"`
	Distance string `json:"distance"`
}

func (c *Client) CollectionInfo(
	ctx context.Context,
) (*CollectionInfo, error) {
	data, err := c.request(
		ctx,
		http.MethodGet,
		c.collectionPath(),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("get collection info: %w", err)
	}

	var result struct {
		Result CollectionInfo `json:"result"`
		Status string         `json:"status"`
	}

	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("decode collection info: %w", err)
	}

	return &result.Result, nil
}

func (c *Client) EnsureCollection(ctx context.Context) error {
	info, err := c.CollectionInfo(ctx)

	if err == nil {
		return c.validateCollection(info)
	}

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		return err
	}

	body := map[string]any{
		"vectors": map[string]any{
			"size":     c.vectorSize,
			"distance": c.distance,
		},
	}

	_, err = c.request(
		ctx,
		http.MethodPut,
		c.collectionPath(),
		body,
	)
	if err != nil {
		// 可能存在并发创建：重新查询并校验。
		info, getErr := c.CollectionInfo(ctx)
		if getErr == nil {
			return c.validateCollection(info)
		}
		return fmt.Errorf("create collection: %w", err)
	}

	info, err = c.CollectionInfo(ctx)
	if err != nil {
		return fmt.Errorf("verify created collection: %w", err)
	}

	return c.validateCollection(info)
}

func (c *Client) validateCollection(info *CollectionInfo) error {
	if info == nil {
		return fmt.Errorf("qdrant collection info is empty")
	}

	actualSize := info.Config.Params.Vectors.Size
	actualDistance := info.Config.Params.Vectors.Distance

	if actualSize != c.vectorSize {
		return fmt.Errorf(
			"qdrant vector size mismatch: configured=%d, actual=%d",
			c.vectorSize,
			actualSize,
		)
	}

	if !strings.EqualFold(actualDistance, c.distance) {
		return fmt.Errorf(
			"qdrant distance mismatch: configured=%s, actual=%s",
			c.distance,
			actualDistance,
		)
	}

	return nil
}
