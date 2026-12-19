
import gc
import threading

import numpy as np
import torch
from FlagEmbedding import BGEM3FlagModel

from app.config import settings


class BGEEmbeddingModel:

    def __init__(self):
        self.model = None
        self.lock = threading.Lock()
        self.load_lock = threading.Lock()

    def load(self):
        # 防止重复加载
        with self.load_lock:
            if self.model is not None:
                return

            print(f"Loading model: {settings.MODEL_NAME}")
            print(f"Device: {settings.DEVICE}")

            # CPU 线程控制，减少资源竞争
            if str(settings.DEVICE).lower() == "cpu":
                torch.set_num_threads(2)

                try:
                    torch.set_num_interop_threads(1)
                except RuntimeError:
                    pass

            gc.collect()

            try:
                model = BGEM3FlagModel(
                    settings.MODEL_NAME,
                    use_fp16=False,
                    devices=settings.DEVICE,
                )

                # 模型完全加载成功后再赋值
                self.model = model

                print("BGE-M3 loaded successfully")

            except Exception:
                self.model = None
                gc.collect()
                raise

    def is_loaded(self):
        return self.model is not None

    def encode(self, texts: list[str]) -> list[list[float]]:

        if self.model is None:
            raise RuntimeError("BGE-M3 model is not loaded")

        if not texts:
            raise ValueError("texts cannot be empty")

        # 清理输入文本
        texts = [
            text.strip()
            for text in texts
            if isinstance(text, str) and text.strip()
        ]

        if not texts:
            raise ValueError("No valid texts provided")

        with self.lock:

            # 低内存环境限制批次大小
            batch_size = min(settings.BATCH_SIZE, 1)

            output = self.model.encode(
                texts,
                batch_size=batch_size,
                max_length=min(settings.MAX_LENGTH, 512),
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
