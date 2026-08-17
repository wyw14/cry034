insert into template_versions(id,project_id,version_no,state) values ('demo-v1','demo',1,'deactivated'),('demo-v2','demo',2,'published') on conflict do nothing;
