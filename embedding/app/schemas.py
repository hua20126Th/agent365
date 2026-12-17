
from pydantic import BaseModel, Field, field_validator
from typing import List


class EmbedRequest(BaseModel):
    texts: List[str] = Field(
        ...,
        min_length=1,
        max_length=64,
        description="待向量化文本"
    )

    @field_validator("texts")
    @classmethod
    def validate_texts(cls, values):
        for text in values:
            if not text or not text.strip():
                raise ValueError("文本不能为空")

        return values


class EmbedResponse(BaseModel):
    model: str
    dimension: int
    vectors: List[List[float]]


class HealthResponse(BaseModel):
    status: str
    model: str
    device: str
    dimension: int
    model_loaded: bool
