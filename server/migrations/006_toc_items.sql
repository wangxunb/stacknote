-- 006: 目录项由用户显式指定父级/子级，不再依赖 h2/h3/h4 标签自动推断。
-- heading_index 是该标题在正文全部标题（h2/h3/h4 按文档顺序）中的序号，从 0 开始；
-- level 取值：1=父级，2=子级。表里没有某篇教程的任一记录时，读取阶段按
-- h2=父级、h3=子级 兜底一次，保证老文章升级后目录不空。
CREATE TABLE IF NOT EXISTS tutorial_toc_items (
  tutorial_id BIGINT UNSIGNED NOT NULL,
  heading_index SMALLINT UNSIGNED NOT NULL,
  level TINYINT UNSIGNED NOT NULL,
  PRIMARY KEY (tutorial_id, heading_index),
  CONSTRAINT fk_toc_items_tutorial FOREIGN KEY (tutorial_id) REFERENCES tutorials (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
