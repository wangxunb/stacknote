export interface Category {
  id: number
  name: string
  description: string
  sort_order: number
  count?: number
}

export interface Tag {
  id: number
  name: string
  count?: number
}

export interface Attachment {
  id: number
  tutorial_id?: number
  tutorial_name?: string
  name: string
  mime_type: string
  size_bytes: number
  downloads: number
  created_at: string
}

export interface TutorialSummary {
  id: number
  title: string
  summary: string
  category: Category
  tags: Tag[]
  cover_url: string
  read_time: number
  views: number
  likes: number
  comments_count: number
  featured: boolean
  status?: number
  author_name?: string
  published_at?: string
  updated_at: string
}

export interface TocItem {
  index: number
  level: 0 | 1 | 2
}

export interface TutorialDetail extends TutorialSummary {
  content_html: string
  toc_depth: number
  toc_items: TocItem[]
  liked: boolean
  attachments: Attachment[]
}

export interface CommentItem {
  id: number
  tutorial_id: number
  tutorial?: string
  parent_id?: number
  name: string
  avatar_url: string
  content: string
  status: number
  is_admin?: boolean
  created_at: string
  published_at?: string
}

export interface SiteStats {
  tutorials: number
  views: number
  likes: number
  categories: number
}

export interface Bootstrap {
  stats: SiteStats
  categories: Category[]
  featured: TutorialSummary | null
}

export interface DayViews {
  date: string
  views: number
}

export interface AdminStats {
  published: number
  drafts: number
  views: number
  likes: number
  pending_comments: number
  daily_views: DayViews[]
  recent: TutorialSummary[]
}

export interface Paged<T> {
  items: T[]
  total: number
  page?: number
  page_size?: number
}

export interface AdminUser {
  username: string
  csrf_token: string
}

export interface AdminSession {
  admin: AdminUser
  expires_at: string
}

export interface ImageUpload {
  url: string
  width: number
  height: number
  variants: Record<string, string>
}

export interface TutorialPayload {
  title: string
  summary: string
  content_html: string
  category_id: number
  tag_ids: number[]
  cover_url: string
  status: number
  featured: boolean
  toc_depth: number
  toc_items: TocItem[]
}

export interface ListFilter {
  category?: string
  tag?: string
  q?: string
  sort?: 'latest' | 'popular' | 'views' | 'updated'
  page?: number
  page_size?: number
  status?: 'draft' | 'published'
}
