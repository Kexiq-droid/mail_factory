-- Freeze template attachments per template version.
ALTER TABLE template_attachments ADD COLUMN template_version_id INTEGER REFERENCES template_versions(id) ON DELETE CASCADE;
ALTER TABLE template_attachments ADD COLUMN sha256 TEXT;
CREATE INDEX idx_template_attachments_version ON template_attachments(template_version_id);
