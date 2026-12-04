
CREATE TABLE IF NOT EXISTS chats(id TEXT PRIMARY KEY,workspace TEXT NOT NULL,title TEXT NOT NULL,active_session TEXT NOT NULL DEFAULT '',next_seq INTEGER NOT NULL DEFAULT 1,generation INTEGER NOT NULL DEFAULT 1,deleting INTEGER NOT NULL DEFAULT 0 CHECK(deleting IN (0,1)),updated_at INTEGER NOT NULL DEFAULT 0,workspace_key TEXT NOT NULL,search_title TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS chat_deleting ON chats(deleting,id);
CREATE INDEX IF NOT EXISTS chat_workspace ON chats(workspace,id);
CREATE INDEX IF NOT EXISTS directory_all ON chats(updated_at DESC,id);
CREATE INDEX IF NOT EXISTS directory_workspace ON chats(workspace_key,updated_at DESC,id);
CREATE TABLE IF NOT EXISTS provider_sessions(id TEXT PRIMARY KEY,chat_id TEXT NOT NULL REFERENCES chats(id),provider TEXT NOT NULL,native_id TEXT NOT NULL,model TEXT NOT NULL,options BLOB NOT NULL,state TEXT NOT NULL DEFAULT 'active',export_name TEXT NOT NULL DEFAULT '',export_through INTEGER NOT NULL DEFAULT 0 CHECK(export_through>=0),export_bytes INTEGER NOT NULL DEFAULT 0 CHECK(export_bytes>=0),export_sha256 TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS session_chat ON provider_sessions(chat_id,id);
CREATE TABLE IF NOT EXISTS messages(chat_id TEXT NOT NULL REFERENCES chats(id),seq INTEGER NOT NULL,session_id TEXT NOT NULL REFERENCES provider_sessions(id),event_id TEXT NOT NULL,role TEXT NOT NULL,kind TEXT NOT NULL,time TEXT NOT NULL,metadata BLOB NOT NULL,complete INTEGER NOT NULL DEFAULT 0,text_bytes INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(chat_id,seq),UNIQUE(session_id,event_id));
CREATE TABLE IF NOT EXISTS message_text(chat_id TEXT NOT NULL,seq INTEGER NOT NULL,kind TEXT NOT NULL,chunk_no INTEGER NOT NULL,start_byte INTEGER NOT NULL,bytes BLOB NOT NULL CHECK(length(bytes)<=65536),PRIMARY KEY(chat_id,seq,kind,chunk_no),FOREIGN KEY(chat_id,seq) REFERENCES messages(chat_id,seq)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS message_pictures(chat_id TEXT NOT NULL,seq INTEGER NOT NULL,picture_hash TEXT NOT NULL,media_type TEXT NOT NULL,position INTEGER NOT NULL,PRIMARY KEY(chat_id,seq,position),FOREIGN KEY(chat_id,seq) REFERENCES messages(chat_id,seq)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS picture_references ON message_pictures(picture_hash);
CREATE INDEX IF NOT EXISTS text_range ON message_text(chat_id,seq,kind,start_byte);
CREATE INDEX IF NOT EXISTS prompt_range ON messages(chat_id,role,seq);
PRAGMA user_version=4;