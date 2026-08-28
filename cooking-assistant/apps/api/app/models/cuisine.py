from __future__ import annotations

from sqlalchemy import ForeignKey, String, UniqueConstraint
from sqlalchemy.orm import Mapped, mapped_column, relationship

from app.core.database import Base, TimestampMixin


class Cuisine(TimestampMixin, Base):
    __tablename__ = "cuisines"

    id: Mapped[int] = mapped_column(primary_key=True)
    slug: Mapped[str] = mapped_column(String(64), unique=True, index=True, nullable=False)
    country_code: Mapped[str] = mapped_column(String(8), nullable=False)

    translations = relationship("CuisineTranslation", back_populates="cuisine", cascade="all, delete-orphan")
    recipes = relationship("Recipe", back_populates="cuisine")


class CuisineTranslation(Base):
    __tablename__ = "cuisine_translations"
    __table_args__ = (UniqueConstraint("cuisine_id", "language"),)

    id: Mapped[int] = mapped_column(primary_key=True)
    cuisine_id: Mapped[int] = mapped_column(ForeignKey("cuisines.id", ondelete="CASCADE"), nullable=False)
    language: Mapped[str] = mapped_column(String(8), nullable=False)
    name: Mapped[str] = mapped_column(String(128), nullable=False)

    cuisine = relationship("Cuisine", back_populates="translations")
