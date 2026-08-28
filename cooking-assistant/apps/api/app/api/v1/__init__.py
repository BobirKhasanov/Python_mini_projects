from fastapi import APIRouter

from app.api.v1 import admin, auth, cooking, lists, recipes

api_router = APIRouter()
api_router.include_router(auth.router, tags=["auth"])
api_router.include_router(recipes.router, tags=["recipes"])
api_router.include_router(cooking.router, tags=["cooking"])
api_router.include_router(lists.router, tags=["lists"])
api_router.include_router(admin.router, tags=["admin"])
