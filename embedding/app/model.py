
import threading
import numpy as np

from FlagEmbedding import BGEM3FlagModel
from app.config import settings


class BGEEmbeddingModel:

    def __init__(self):
        self.model = None
        self.lock = threading.Lock()

    def load(self):
        if self.model is not None:
            return

        print(f"Loading model: {settings.MODEL_NAME}")
        print(f"Device: {settings.DEVICE}")

        self.model = BGEM3FlagModel(
            settings.MODEL_NAME,
            use_fp16=False,
            devices=settings.DEVICE,
        )

        print("BGE-M3 loaded successfully")

    def is_loaded(self):
        return self.model is not None

    def encode(self, texts: list[str]) -> list[list[float]]:
        if self.model is None:
            raise RuntimeError("BGE-M3 model is not loaded")

        with self.lock:
            output = self.model.encode(
                texts,
                batch_size=settings.BATCH_SIZE,
                max_length=settings.MAX_LENGTH,
                return_dense=True,
                return_sparse=False,
                return_colbert_vecs=False,
            )

        vectors = np.asarray(
            output["dense_vecs"],
            dtype=np.float32,
        )

        if vectors.ndim != 2:
            raise RuntimeError("Invalid embedding output shape")

        if vectors.shape[1] != settings.VECTOR_DIMENSION:
            raise RuntimeError(
                f"Expected dimension {settings.VECTOR_DIMENSION}, "
                f"got {vectors.shape[1]}"
            )

        if not np.isfinite(vectors).all():
            raise RuntimeError("Embedding contains invalid values")

        return vectors.tolist()


embedding_model = BGEEmbeddingModel()
