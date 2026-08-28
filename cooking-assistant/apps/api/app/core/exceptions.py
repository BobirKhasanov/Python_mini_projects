from typing import Any


class APIError(Exception):
    def __init__(self, code: str, message: str, status_code: int = 400, details: Any = None) -> None:
        super().__init__(message)
        self.code = code
        self.message = message
        self.status_code = status_code
        self.details = details


class UnauthorizedError(APIError):
    def __init__(self, message: str = "Authentication required") -> None:
        super().__init__("UNAUTHORIZED", message, 401)


class ForbiddenError(APIError):
    def __init__(self, message: str = "Not allowed") -> None:
        super().__init__("FORBIDDEN", message, 403)


class NotFoundError(APIError):
    def __init__(self, code: str, message: str) -> None:
        super().__init__(code, message, 404)


class ValidationFailedError(APIError):
    def __init__(self, message: str, details: Any = None) -> None:
        super().__init__("VALIDATION_ERROR", message, 422, details)
