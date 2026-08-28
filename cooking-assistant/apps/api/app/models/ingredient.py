from __future__ import annotations

from sqlalchemy import ForeignKey, String, UniqueConstraint
from sqlalchemy.orm import Mapped, mapped_column, relationship

from app.core.database import Base, TimestampMixin


class Ingredient(TimestampMixin, Base):
    __tablename__ = "ingredients"

    id: Mapped[int] = mapped_column(primary_key=True)
    slug: Mapped[str] = mapped_column(String(64), unique=True, index=True, nullable=False)
    default_unit: Mapped[str] = mapped_column(String(16), nullable=False)
    emoji: Mapped[str | None] = mapped_column(String(16), nullable=True)

    translations = relationship(
        "IngredientTranslation",
        back_populates="ingredient",
        cascade="all, delete-orphan",
    )


class IngredientTranslation(Base):
    __tablename__ = "ingredient_translations"
    __table_args__ = (UniqueConstraint("ingredient_id", "language"),)

    id: Mapped[int] = mapped_column(primary_key=True)
    ingredient_id: Mapped[int] = mapped_column(ForeignKey("ingredients.id", ondelete="CASCADE"), nullable=False)
    language: Mapped[str] = mapped_column(String(8), nullable=False)
    name: Mapped[str] = mapped_column(String(128), nullable=False)

    ingredient = relationship("Ingredient", back_populates="translations")
