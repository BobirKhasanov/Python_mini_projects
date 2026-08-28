from collections import defaultdict
from time import time

from starlette.middleware.base import BaseHTTPMiddleware
from starlette.requests import Request
from starlette.responses import JSONResponse, Response

from app.core.config import get_settings


class RateLimitMiddleware(BaseHTTPMiddleware):
    def __init__(self, app) -> None:  # type: ignore[no-untyped-def]
        super().__init__(app)
        self._hits: dict[str, list[float]] = defaultdict(list)

    async def dispatch(self, request: Request, call_next) -> Response:  # type: ignore[no-untyped-def]
        settings = get_settings()
        if request.url.path in {"/health", "/api/v1/health"}:
            return await call_next(request)

        identity = request.client.host if request.client else "unknown"
        now = time()
        window = 60.0
        bucket = [stamp for stamp in self._hits[identity] if now - stamp < window]
        if len(bucket) >= settings.rate_limit_per_minute:
            return JSONResponse(
                {"error": {"code": "RATE_LIMITED", "message": "Too many requests"}},
                status_code=429,
            )
        bucket.append(now)
        self._hits[identity] = bucket
        return await call_next(request)
