UPDATE rooms SET mode = 'private' WHERE mode = 'public';
ALTER TABLE rooms MODIFY mode ENUM('private','practice') NOT NULL;
