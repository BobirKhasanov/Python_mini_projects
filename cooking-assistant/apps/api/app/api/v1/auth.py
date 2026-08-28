from fastapi import APIRouter, Depends
from sqlalchemy.ext.asyncio import AsyncSession

from app.core.database import get_db
from app.core.deps import get_current_user
from app.models.user import User
from app.schemas.common import AuthResponse, DevAuthRequest, TelegramAuthRequest, UpdateMeRequest, UserOut
from app.services.auth import AuthService

router = APIRouter()


@router.post("/auth/telegram", response_model=AuthResponse)
async def auth_telegram(body: TelegramAuthRequest, db: AsyncSession = Depends(get_db)) -> AuthResponse:
    token, user = await AuthService(db).authenticate_telegram(body.init_data)
    return AuthResponse(access_token=token, user=UserOut.model_validate(user))


@router.post("/auth/dev", response_model=AuthResponse)
async def auth_dev(body: DevAuthRequest, db: AsyncSession = Depends(get_db)) -> AuthResponse:
    token, user = await AuthService(db).authenticate_dev(body.secret, body.first_name, body.language)
    return AuthResponse(access_token=token, user=UserOut.model_validate(user))


@router.get("/me", response_model=UserOut)
async def me(user: User = Depends(get_current_user)) -> UserOut:
    return UserOut.model_validate(user)


@router.patch("/me", response_model=UserOut)
async def update_me(
    body: UpdateMeRequest,
    user: User = Depends(get_current_user),
    db: AsyncSession = Depends(get_db),
) -> UserOut:
    updated = await AuthService(db).update_me(user, **body.model_dump())
    return UserOut.model_validate(updated)
