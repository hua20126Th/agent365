
import secrets
from contextlib import asynccontextmanager

from fastapi import FastAPI, HTTPException, Header
from fastapi.concurrency import run_in_threadpool

from app.config import settings
from app.model import embedding_model
from app.schemas import EmbedRequest, EmbedResponse, HealthResponse


@asynccontextmanager
async def lifespan(app: FastAPI):
    embedding_model.load()
    yield
    print("Embedding service stopped")


app = FastAPI(
    title=settings.APP_NAME,
    version=settings.APP_VERSION,
    description="Agent 365 BGE-M3 Embedding API",
    lifespan=lifespan,
)


def verify_api_key(authorization: str | None):
    if not settings.API_KEY:
        return

    expected = f"Bearer {settings.API_KEY}"

    if authorization is None or not secrets.compare_digest(
        authorization,
        expected,
    ):
        raise HTTPException(
            status_code=401,
            detail="Invalid API key",
        )


@app.get("/health", response_model=HealthResponse)
async def health():
    return HealthResponse(
        status="ok" if embedding_model.is_loaded() else "loading",
        model=settings.MODEL_NAME,
        device=settings.DEVICE,
        dimension=settings.VECTOR_DIMENSION,
        model_loaded=embedding_model.is_loaded(),
    )


@app.post("/embed", response_model=EmbedResponse)
async def embed(
    request: EmbedRequest,
    authorization: str | None = Header(default=None),
):
    verify_api_key(authorization)

    if not embedding_model.is_loaded():
        raise HTTPException(
            status_code=503,
            detail="Embedding model is not ready",
        )

    texts = [text.strip() for text in request.texts]

    try:
        vectors = await run_in_threadpool(
            embedding_model.encode,
            texts,
        )

        return EmbedResponse(
            model=settings.MODEL_NAME,
            dimension=settings.VECTOR_DIMENSION,
            vectors=vectors,
        )

    except Exception as exc:
        print(f"Embedding error: {type(exc).__name__}: {exc}")

        raise HTTPException(
            status_code=500,
            detail="Embedding inference failed",
        ) from exc
