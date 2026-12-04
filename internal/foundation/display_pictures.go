package foundation

import "context"

type DisplayPicture struct {
	MessageKey
	Picture
}

// ReadDisplayHistoryPictures pages attachments from the original raw versions
// of one readable item. Both cursor coordinates are exclusive and bounded by
// the item's authorized segment fence and committed projection watermark.
func (s *Store) ReadDisplayHistoryPictures(ctx context.Context, destination string, key MessageKey, fence, sourceBefore, pictureBefore int64) ([]DisplayPicture, bool, error) {
	if sourceBefore < 0 || pictureBefore < 0 {
		return nil, false, ErrInvalid
	}
	var out []DisplayPicture
	var more bool
	err := s.WithHistorySegmentRead(ctx, destination, key.ChatID, fence, func(scoped context.Context) error {
		if err := s.AuthorizeHistoryMessageAtFence(scoped, destination, key, fence); err != nil {
			return err
		}
		var err error
		out, more, err = s.readDisplayPictures(scoped, key, fence, sourceBefore, pictureBefore)
		return err
	})
	return out, more, err
}

func (s *Store) readDisplayPictures(ctx context.Context, key MessageKey, fence, sourceBefore, pictureBefore int64) ([]DisplayPicture, bool, error) {
	if sourceBefore == 0 {
		sourceBefore = 1<<63 - 1
		pictureBefore = 1<<63 - 1
	}
	rows, err := s.db.QueryContext(ctx, `SELECT p.seq,p.picture_hash,p.media_type,p.position FROM display_versions v JOIN message_pictures p ON p.chat_id=v.chat_id AND p.seq=v.source_seq JOIN display_state d ON d.chat_id=v.chat_id WHERE v.chat_id=? AND v.item_seq=? AND v.source_seq<=? AND v.source_seq<=d.through_seq AND (p.seq<? OR p.seq=? AND p.position<?) ORDER BY p.seq DESC,p.position DESC LIMIT 33`, key.ChatID, key.Seq, fence, sourceBefore, sourceBefore, pictureBefore)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []DisplayPicture{}
	for rows.Next() {
		if len(out) == 32 {
			return out, true, nil
		}
		p := DisplayPicture{MessageKey: MessageKey{ChatID: key.ChatID}}
		if err = rows.Scan(&p.Seq, &p.Hash, &p.MediaType, &p.Position); err != nil {
			return nil, false, err
		}
		out = append(out, p)
	}
	return out, false, rows.Err()
}
