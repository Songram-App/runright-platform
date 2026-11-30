-- conversation_id must be nullable: the FK uses ON DELETE SET NULL, and tool calls made outside a chat have no conversation.
ALTER TABLE assistant_action_log ALTER COLUMN conversation_id DROP NOT NULL;
