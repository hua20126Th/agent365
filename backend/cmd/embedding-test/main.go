package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"agent-365/backend/internal/modelcenter/embedding"
	"agent-365/backend/internal/modelcenter/provider"
)

func main() {
	client, err := embedding.NewBGEClient(
		embedding.BGEConfig{
			BaseURL: "http://127.0.0.1:8000",
			Timeout: 180 * time.Second,
		},
	)
	if err != nil {
		log.Fatal(err)
	}

	service := embedding.NewEmbeddingService(client)

	result, err := service.Embed(
		context.Background(),
		&provider.EmbeddingRequest{
			Model: "bge-m3",
			Input: []string{
				"什么是 Agent 365 企业级智能体平台？",
				"什么是 RAG 检索增强生成？",
				"什么是企业级多租户系统？",
			},
		},
	)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("模型:", result.Model)
	fmt.Println("向量维度:", result.Dimension)
	fmt.Println("文本数量:", len(result.Vectors))

	for i, vector := range result.Vectors {
		fmt.Printf(
			"第 %d 条文本：向量维度=%d，前5个值=%v\n",
			i+1,
			len(vector),
			vector[:min(5, len(vector))],
		)
	}
}
