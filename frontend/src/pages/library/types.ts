import type { ScrapeItem } from "@/pages/scrape/types";

export interface LibraryMetadata {
  provider?: string;
  providerId?: string;
  title?: string;
  originalTitle?: string;
  plot?: string;
  year?: number;
  release?: string;
  runtime?: number;
  rating?: number;
  code?: string;
  studio?: string;
  publisher?: string;
  series?: string;
  directors?: string[];
  actors?: string[];
  tags?: string[];
  genres?: string[];
  posterUrls?: string[];
  fanartUrls?: string[];
  thumbUrls?: string[];
  sourceUrl?: string;
}

export interface LibraryItem {
  item: ScrapeItem;
  metadata?: LibraryMetadata;
  sourceUrl?: string;
  posterUrl?: string;
}

export interface LibraryResponse {
  items: LibraryItem[];
  total: number;
}
