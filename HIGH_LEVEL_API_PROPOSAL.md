# Proposed high-level API inventory

Reference: the local PyroTGFork methods directory. Names below are reference method names; final Go names and signatures will follow Go conventions.

This inventory proposes feature coverage, not necessarily a one-to-one Go method for every Python convenience wrapper. Methods already provided in gaespagram will be retained or adapted. Runtime decorators, async generators and utility methods need Go-native equivalents.

## Advanced and peer resolution (3)

`invoke`, `resolve_peer`, `save_file`

## Authentication and sessions (19)

`accept_terms_of_service`, `check_password`, `connect`, `disconnect`, `get_active_sessions`, `get_option`, `get_password_hint`, `initialize`, `log_out`, `recover_password`, `resend_code`, `send_code`, `send_recovery_code`, `sign_in`, `sign_in_bot`, `sign_up`, `terminate`, `terminate_all_other_sessions`, `terminate_session`

## Bots and inline interactions (27)

`answer_callback_query`, `answer_guest_query`, `answer_inline_query`, `answer_web_app_query`, `delete_bot_commands`, `get_bot_commands`, `get_bot_default_privileges`, `get_bot_info_description`, `get_bot_info_short_description`, `get_bot_name`, `get_chat_menu_button`, `get_game_high_scores`, `get_inline_bot_results`, `get_owned_bots`, `get_similar_bots`, `request_callback_answer`, `send_game`, `send_inline_bot_result`, `send_message_draft`, `send_web_app_custom_request`, `set_bot_commands`, `set_bot_default_privileges`, `set_bot_info_description`, `set_bot_info_short_description`, `set_bot_name`, `set_chat_menu_button`, `set_game_score`

## Business and payments (11)

`answer_pre_checkout_query`, `answer_shipping_query`, `create_invoice_link`, `get_available_gifts`, `get_business_connection`, `get_collectible_item_info`, `get_owned_star_count`, `get_payment_form`, `refund_star_payment`, `send_invoice`, `send_payment_form`

## Forum topics (11)

`close_forum_topic`, `create_forum_topic`, `delete_forum_topic`, `edit_forum_topic`, `get_forum_topic`, `get_forum_topic_icon_stickers`, `get_forum_topics`, `hide_forum_topic`, `reopen_forum_topic`, `toggle_forum_topic_is_pinned`, `unhide_forum_topic`

## Chats, groups and channels (53)

`add_chat_members`, `add_profile_audio`, `archive_chats`, `ban_chat_member`, `create_channel`, `create_group`, `create_supergroup`, `delete_all_message_reactions`, `delete_channel`, `delete_chat_photo`, `delete_message_reaction`, `delete_supergroup`, `delete_user_history`, `get_chat`, `get_chat_audios`, `get_chat_audios_count`, `get_chat_event_log`, `get_chat_member`, `get_chat_members`, `get_chat_members_count`, `get_chat_online_count`, `get_created_chats`, `get_dialogs`, `get_dialogs_count`, `get_direct_messages_topics`, `get_direct_messages_topics_by_id`, `get_nearby_chats`, `get_send_as_chats`, `join_chat`, `leave_chat`, `mark_chat_unread`, `pin_chat_message`, `promote_chat_member`, `remove_profile_audio`, `restrict_chat_member`, `search_chats`, `set_administrator_title`, `set_chat_description`, `set_chat_direct_messages_group`, `set_chat_message_auto_delete_time`, `set_chat_permissions`, `set_chat_photo`, `set_chat_protected_content`, `set_chat_title`, `set_chat_username`, `set_profile_audio_position`, `set_send_as_chat`, `set_slow_mode`, `transfer_chat_ownership`, `unarchive_chats`, `unban_chat_member`, `unpin_all_chat_messages`, `unpin_chat_message`

## Contacts (5)

`add_contact`, `delete_contacts`, `get_contacts`, `get_contacts_count`, `import_contacts`

## Invite links and join requests (17)

`approve_all_chat_join_requests`, `approve_chat_join_request`, `create_chat_invite_link`, `decline_all_chat_join_requests`, `decline_chat_join_request`, `delete_chat_admin_invite_links`, `delete_chat_invite_link`, `edit_chat_invite_link`, `export_chat_invite_link`, `get_chat_admin_invite_links`, `get_chat_admin_invite_links_count`, `get_chat_admins_with_invite_links`, `get_chat_invite_link`, `get_chat_invite_link_joiners`, `get_chat_invite_link_joiners_count`, `get_chat_join_requests`, `revoke_chat_invite_link`

## Messages and media (64)

`add_paid_message_reaction`, `add_poll_option`, `copy_media_group`, `copy_message`, `count_public_messages_by_tag`, `delete_chat_history`, `delete_messages`, `delete_poll_option`, `download_media`, `edit_cached_media`, `edit_inline_caption`, `edit_inline_media`, `edit_inline_reply_markup`, `edit_inline_text`, `edit_message_caption`, `edit_message_checklist`, `edit_message_media`, `edit_message_reply_markup`, `edit_message_text`, `forward_messages`, `get_chat_history`, `get_chat_history_count`, `get_chat_sponsored_messages`, `get_custom_emoji_stickers`, `get_discussion_message`, `get_discussion_replies`, `get_discussion_replies_count`, `get_media_group`, `get_messages`, `inline_session`, `mark_checklist_tasks_as_done`, `read_chat_history`, `retract_vote`, `search_global`, `search_global_count`, `search_messages`, `search_messages_count`, `search_public_messages_by_tag`, `send_animation`, `send_audio`, `send_cached_media`, `send_chat_action`, `send_checklist`, `send_contact`, `send_dice`, `send_document`, `send_location`, `send_media_group`, `send_message`, `send_paid_media`, `send_photo`, `send_poll`, `send_screenshot_notification`, `send_sticker`, `send_venue`, `send_video`, `send_video_note`, `send_voice`, `set_reaction`, `stop_poll`, `stream_media`, `translate_text`, `view_messages`, `vote_poll`

## Cloud password (3)

`change_cloud_password`, `enable_cloud_password`, `remove_cloud_password`

## Voice and video chats (5)

`create_video_chat`, `discard_group_call`, `get_video_chat_rtmp_url`, `invite_group_call_participants`, `load_group_call_participants`

## Stickers and effects (2)

`get_message_effects`, `get_stickers`

## Stories (10)

`can_post_story`, `delete_stories`, `edit_story`, `forward_story`, `get_chat_active_stories`, `get_chat_archived_stories`, `get_stories`, `hide_my_story_view`, `post_story`, `toggle_story_is_posted_to_chat_page`

## Users and profile (18)

`block_user`, `delete_account`, `delete_profile_photos`, `get_chat_photos`, `get_chat_photos_count`, `get_common_chats`, `get_default_emoji_statuses`, `get_me`, `get_user_personal_chat_messages`, `get_users`, `set_birthdate`, `set_emoji_status`, `set_personal_chat`, `set_profile_photo`, `set_username`, `unblock_user`, `update_profile`, `update_status`

## Update handlers (20)

`on_bot_business_connection`, `on_bot_purchased_paid_media`, `on_callback_query`, `on_chat_join_request`, `on_chat_member_updated`, `on_chosen_inline_result`, `on_deleted_messages`, `on_disconnect`, `on_edited_message`, `on_inline_query`, `on_managed_bot`, `on_message`, `on_message_reaction_count_updated`, `on_message_reaction_updated`, `on_poll`, `on_pre_checkout_query`, `on_raw_update`, `on_shipping_query`, `on_story`, `on_user_status`

## Client utilities (10)

`add_handler`, `compose`, `export_session_string`, `idle`, `remove_handler`, `restart`, `run`, `start`, `stop`, `stop_transmission`
