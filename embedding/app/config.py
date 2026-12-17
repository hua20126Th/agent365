
import os
from dotenv import load_dotenv

load_dotenv()

class Settings:
    APP_NAME = os.getenv("APP_NAME", "Agent365 Embedding Service")
    APP_VERSION = "1.0.0"

    HOST = os.getenv("HOST", "127.0.0.1")
    PORT = int(os.getenv("PORT", "8000"))

    MODEL_NAME = os.getenv("MODEL_NAME", "BAAI/bge-m3")
    DEVICE = os.getenv("DEVICE", "cpu")

    VECTOR_DIMENSION = int(os.getenv("VECTOR_DIMENSION", "1024"))
    MAX_LENGTH = int(os.getenv("MAX_LENGTH", "512"))
    BATCH_SIZE = int(os.getenv("BATCH_SIZE", "4"))
    MAX_BATCH_SIZE = int(os.getenv("MAX_BATCH_SIZE", "64"))

    API_KEY = os.getenv("EMBEDDING_API_KEY", "")

settings = Settings()
