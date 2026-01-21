-- 顺序注意：先删掉依赖表，再删主表
-- 使用 CASCADE 自动删除依赖对象（外键约束、索引等）
DROP TABLE IF EXISTS token_blacklist CASCADE;
DROP TABLE IF EXISTS file_chunk CASCADE;
DROP TABLE IF EXISTS upload_chunk CASCADE;
DROP TABLE IF EXISTS upload_task CASCADE;
DROP TABLE IF EXISTS file_share CASCADE;
DROP TABLE IF EXISTS file_metadata CASCADE;
DROP TABLE IF EXISTS app_user CASCADE;

-- 用户表 (避免使用 PostgreSQL 保留关键字 user，改为 app_user)
CREATE TABLE app_user
(
    id            BIGSERIAL PRIMARY KEY,
    username      VARCHAR(64)  NOT NULL UNIQUE,
    password_hash VARCHAR(256) NOT NULL,
    email         VARCHAR(128), -- 可空，多个 NULL 可以共存，非 NULL 值必须唯一
    created_at    TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

-- 邮箱唯一约束：只对非 NULL 值生效（PostgreSQL 的 UNIQUE 约束默认允许多个 NULL）
CREATE UNIQUE INDEX IF NOT EXISTS uq_user_email ON app_user (email) WHERE email IS NOT NULL;


-- 拓展文件元信息表（更细粒度控制）
CREATE TABLE file_metadata
(
    id              BIGSERIAL PRIMARY KEY,
    owner_id        BIGINT       NOT NULL,
    parent_id       BIGINT       NOT NULL DEFAULT 0,
    name            VARCHAR(255) NOT NULL,
    name_unique_key TEXT         NOT NULL,
    is_dir          BOOLEAN               DEFAULT FALSE,
    size            BIGINT                DEFAULT 0,
    mime_type       VARCHAR(255),
    storage_key     TEXT,                    -- 逻辑合并文件为空
    storage_engine  VARCHAR(32)  NOT NULL DEFAULT 'local',
    etag            CHAR(32),
    hash_sha256     CHAR(64),
    is_deleted      BOOLEAN               DEFAULT FALSE,
    deleted_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ           DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ           DEFAULT CURRENT_TIMESTAMP
);

-- 外键与索引
ALTER TABLE file_metadata
    ADD CONSTRAINT fk_file_owner FOREIGN KEY (owner_id) REFERENCES app_user (id) ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_file_owner_parent ON file_metadata (owner_id, parent_id);
CREATE INDEX IF NOT EXISTS idx_file_storage_key ON file_metadata (storage_key);
CREATE INDEX IF NOT EXISTS idx_file_hash ON file_metadata (hash_sha256);
CREATE INDEX IF NOT EXISTS idx_file_engine ON file_metadata (storage_engine);
CREATE INDEX IF NOT EXISTS idx_deleted_at ON file_metadata (is_deleted, deleted_at);
CREATE UNIQUE INDEX IF NOT EXISTS uq_user_parent_name ON file_metadata (owner_id, parent_id, name) WHERE is_deleted = false;

-- 分享表（针对 file_metadata 表）
CREATE TABLE file_share
(
    id         BIGSERIAL PRIMARY KEY,
    file_id    BIGINT   NOT NULL,
    owner_id   BIGINT   NOT NULL,
    token      CHAR(32) NOT NULL UNIQUE,
    password   VARCHAR(64),
    expired_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE file_share
    ADD CONSTRAINT fk_share_file FOREIGN KEY (file_id) REFERENCES file_metadata (id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_share_owner ON file_share (owner_id);

CREATE TABLE upload_task
(
    upload_id       BIGINT PRIMARY KEY,        -- 主键，前端唯一标识
    file_name       VARCHAR(255) NOT NULL,     -- 原始文件名
    file_size       BIGINT       NOT NULL,     -- 文件大小（字节）
    mime_type       CHAR(32),                  -- MIME 类型
    chunk_size      INTEGER      NOT NULL,     -- 分片大小（单位：字节）
    total_chunks    INTEGER      NOT NULL,     -- 总分片数
    uploaded_chunks INTEGER     DEFAULT 0,     -- 已上传的分片数
    is_complete     BOOLEAN     DEFAULT FALSE, -- 是否已完成合并
    streaming_hash   CHAR(32),                  -- 流式 hash（已上传分片的 MD5，最终结果）
    md5_state        TEXT,                      -- MD5 内部状态（序列化后的上下文，用于增量计算）
    owner_id        BIGINT,                    -- 上传者（可选）
    created_at      TIMESTAMPTZ DEFAULT now(),
    updated_at      TIMESTAMPTZ DEFAULT now()
);

CREATE TABLE upload_chunk
(
    id          BIGSERIAL PRIMARY KEY,
    upload_id   BIGINT  NOT NULL,
    chunk_index INTEGER NOT NULL,   -- 分片编号，从 0 开始
    chunk_size  INTEGER NOT NULL,   -- 实际该分片大小（最后一个可能小于 chunk_size）
    chunk_md5   TEXT,               -- 可选：用于校验该分片
    storage_key TEXT    NOT NULL,   -- 存储后的唯一标识（如路径/UUID）
    status      INT,
    created_at  TIMESTAMPTZ DEFAULT now(),
    uploaded_at TIMESTAMPTZ DEFAULT now(),
    UNIQUE (upload_id, chunk_index) -- 同一个任务不能重复上传相同分片
);

ALTER TABLE upload_chunk
    ADD CONSTRAINT fk_chunk_task FOREIGN KEY (upload_id) REFERENCES upload_task (upload_id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_upload_chunks ON upload_chunk (upload_id, chunk_index);

-- Token 黑名单表（用于存储已撤销的 access token）
CREATE TABLE token_blacklist
(
    id         BIGSERIAL PRIMARY KEY,
    token_hash VARCHAR(64) NOT NULL UNIQUE,  -- access token 的哈希值（保护隐私）
    expires_at TIMESTAMPTZ NOT NULL,          -- token 的自然过期时间
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_token_blacklist_expires ON token_blacklist (expires_at);

-- 文件分片表（逻辑合并后保留的分片信息）
CREATE TABLE file_chunk
(
    id            BIGSERIAL PRIMARY KEY,
    file_id       BIGINT  NOT NULL,                    -- 关联 file_metadata 的 id
    chunk_index   INTEGER NOT NULL,                    -- 分片序号，从 0 开始
    chunk_size    INTEGER NOT NULL,                    -- 分片大小
    chunk_md5     TEXT    NOT NULL,                    -- 用于去重、校验、秒传
    storage_key   TEXT    NOT NULL,                    -- 存储路径或唯一 key
    storage_engine TEXT    NOT NULL,                   -- 如 minio / local / oss
    created_at    TIMESTAMPTZ DEFAULT now(),
    UNIQUE (file_id, chunk_index)                      -- 同一文件的同一分片不能重复
);

ALTER TABLE file_chunk
    ADD CONSTRAINT fk_file_chunk_file FOREIGN KEY (file_id) REFERENCES file_metadata (id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_file_chunks ON file_chunk (file_id, chunk_index);

-- Seed user (optional)
INSERT INTO app_user
    (id, username, password_hash, email, created_at, updated_at)
VALUES (1, 'tjc', '$2a$14$3KHLYRotjoLHQKhueskNeOgarrYixnZJPw1k.my9I68KBCXZfsUty', NULL, '2025-06-29 17:46:22.098',
        '2025-06-29 17:46:22.098')
ON CONFLICT (id) DO NOTHING;
INSERT INTO public.app_user (id, username, password_hash, email, created_at, updated_at)
VALUES (1983809547285827584, 'zpp', '$2a$14$Qa9xF/1Rg6jkhacEwrU5y.4UvSSlFQuEifIsPU09yhvf7Kthgo3E6', NULL,
        '2025-10-30 16:13:48.129', '2025-10-30 16:13:48.129')
ON CONFLICT (id) DO NOTHING;
