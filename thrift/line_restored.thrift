// Restored Thrift definitions for the in-scope LINE daemon method set.
// Source of record: linejs packages/types/thrift.ts (v3.6.13 def),
// cross-checked against chrline.thrift/line.thrift and the APK baseline.
// PROVISIONAL set: scope re-inventory in progress (2026-12-18).
namespace go linedaemon.thrift.line

enum AccountMigrationPincodeType {
    NOT_APPLICABLE = 0;
    NOT_SET = 1;
    SET = 2;
    NEED_ENFORCED_INPUT = 3;
}

enum ContactCalendarEventType {
}

enum ContactStatus {
    UNSPECIFIED = 0;
    FRIEND = 1;
    FRIEND_BLOCKED = 2;
    RECOMMEND = 3;
    RECOMMEND_BLOCKED = 4;
    DELETED = 5;
    DELETED_BLOCKED = 6;
}

enum ContactType {
    MID = 0;
    PHONE = 1;
    EMAIL = 2;
    USERID = 3;
    PROXIMITY = 4;
    GROUP = 5;
    USER = 6;
    QRCODE = 7;
    PROMOTION_BOT = 8;
    CONTACT_MESSAGE = 9;
    FRIEND_REQUEST = 10;
    BEACON = 11;
    REPAIR = 128;
    FACEBOOK = 2305;
    SINA = 2306;
    RENREN = 2307;
    FEIXIN = 2308;
    BBM = 2309;
}

enum ContentType {
    NONE = 0;
    IMAGE = 1;
    VIDEO = 2;
    AUDIO = 3;
    HTML = 4;
    PDF = 5;
    CALL = 6;
    STICKER = 7;
    PRESENCE = 8;
    GIFT = 9;
    GROUPBOARD = 10;
    APPLINK = 11;
    LINK = 12;
    CONTACT = 13;
    FILE = 14;
    LOCATION = 15;
    POSTNOTIFICATION = 16;
    RICH = 17;
    CHATEVENT = 18;
    MUSIC = 19;
    PAYMENT = 20;
    EXTIMAGE = 21;
    FLEX = 22;
}

enum EmailConfirmationStatus {
    NOT_SPECIFIED = 0;
    NOT_YET = 1;
    DONE = 3;
    NEED_ENFORCED_INPUT = 4;
}

enum ErrorCode {
    ILLEGAL_ARGUMENT = 0;
    AUTHENTICATION_FAILED = 1;
    DB_FAILED = 2;
    INVALID_STATE = 3;
    EXCESSIVE_ACCESS = 4;
    NOT_FOUND = 5;
    INVALID_LENGTH = 6;
    NOT_AVAILABLE_USER = 7;
    NOT_AUTHORIZED_DEVICE = 8;
    INVALID_MID = 9;
    NOT_A_MEMBER = 10;
    INCOMPATIBLE_APP_VERSION = 11;
    NOT_READY = 12;
    NOT_AVAILABLE_SESSION = 13;
    NOT_AUTHORIZED_SESSION = 14;
    SYSTEM_ERROR = 15;
    NO_AVAILABLE_VERIFICATION_METHOD = 16;
    NOT_AUTHENTICATED = 17;
    INVALID_IDENTITY_CREDENTIAL = 18;
    NOT_AVAILABLE_IDENTITY_IDENTIFIER = 19;
    INTERNAL_ERROR = 20;
    NO_SUCH_IDENTITY_IDENFIER = 21;
    DEACTIVATED_ACCOUNT_BOUND_TO_THIS_IDENTITY = 22;
    ILLEGAL_IDENTITY_CREDENTIAL = 23;
    UNKNOWN_CHANNEL = 24;
    NO_SUCH_MESSAGE_BOX = 25;
    NOT_AVAILABLE_MESSAGE_BOX = 26;
    CHANNEL_DOES_NOT_MATCH = 27;
    NOT_YOUR_MESSAGE = 28;
    MESSAGE_DEFINED_ERROR = 29;
    USER_CANNOT_ACCEPT_PRESENTS = 30;
    USER_NOT_STICKER_OWNER = 32;
    MAINTENANCE_ERROR = 33;
    ACCOUNT_NOT_MATCHED = 34;
    ABUSE_BLOCK = 35;
    NOT_FRIEND = 36;
    NOT_ALLOWED_CALL = 37;
    BLOCK_FRIEND = 38;
    INCOMPATIBLE_VOIP_VERSION = 39;
    INVALID_SNS_ACCESS_TOKEN = 40;
    EXTERNAL_SERVICE_NOT_AVAILABLE = 41;
    NOT_ALLOWED_ADD_CONTACT = 42;
    NOT_CERTIFICATED = 43;
    NOT_ALLOWED_SECONDARY_DEVICE = 44;
    INVALID_PIN_CODE = 45;
    EXCEED_FILE_MAX_SIZE = 47;
    EXCEED_DAILY_QUOTA = 48;
    NOT_SUPPORT_SEND_FILE = 49;
    MUST_UPGRADE = 50;
    NOT_AVAILABLE_PIN_CODE_SESSION = 51;
    EXPIRED_REVISION = 52;
    NOT_YET_PHONE_NUMBER = 54;
    BAD_CALL_NUMBER = 55;
    UNAVAILABLE_CALL_NUMBER = 56;
    NOT_SUPPORT_CALL_SERVICE = 57;
    CONGESTION_CONTROL = 58;
    NO_BALANCE = 59;
    NOT_PERMITTED_CALLER_ID = 60;
    NO_CALLER_ID_LIMIT_EXCEEDED = 61;
    CALLER_ID_VERIFICATION_REQUIRED = 62;
    NO_CALLER_ID_LIMIT_EXCEEDED_AND_VERIFICATION_REQUIRED = 63;
    MESSAGE_NOT_FOUND = 64;
    INVALID_ACCOUNT_MIGRATION_PINCODE_FORMAT = 65;
    ACCOUNT_MIGRATION_PINCODE_NOT_MATCHED = 66;
    ACCOUNT_MIGRATION_PINCODE_BLOCKED = 67;
    INVALID_PASSWORD_FORMAT = 69;
    FEATURE_RESTRICTED = 70;
    MESSAGE_NOT_DESTRUCTIBLE = 71;
    PAID_CALL_REDEEM_FAILED = 72;
    PREVENTED_JOIN_BY_TICKET = 73;
    SEND_MESSAGE_NOT_PERMITTED_FROM_LINE_AT = 75;
    SEND_MESSAGE_NOT_PERMITTED_WHILE_AUTO_REPLY = 76;
    SECURITY_CENTER_NOT_VERIFIED = 77;
    SECURITY_CENTER_BLOCKED_BY_SETTING = 78;
    SECURITY_CENTER_BLOCKED = 79;
    TALK_PROXY_EXCEPTION = 80;
    E2EE_INVALID_PROTOCOL = 81;
    E2EE_RETRY_ENCRYPT = 82;
    E2EE_UPDATE_SENDER_KEY = 83;
    E2EE_UPDATE_RECEIVER_KEY = 84;
    E2EE_INVALID_ARGUMENT = 85;
    E2EE_INVALID_VERSION = 86;
    E2EE_SENDER_DISABLED = 87;
    E2EE_RECEIVER_DISABLED = 88;
    E2EE_SENDER_NOT_ALLOWED = 89;
    E2EE_RECEIVER_NOT_ALLOWED = 90;
    E2EE_RESEND_FAIL = 91;
    E2EE_RESEND_OK = 92;
    HITOKOTO_BACKUP_NO_AVAILABLE_DATA = 93;
    E2EE_UPDATE_PRIMARY_DEVICE = 94;
    SUCCESS = 95;
    CANCEL = 96;
    E2EE_PRIMARY_NOT_SUPPORT = 97;
    E2EE_RETRY_PLAIN = 98;
    E2EE_RECREATE_GROUP_KEY = 99;
    E2EE_GROUP_TOO_MANY_MEMBERS = 100;
    SERVER_BUSY = 101;
    NOT_ALLOWED_ADD_FOLLOW = 102;
    INCOMING_FRIEND_REQUEST_LIMIT = 103;
    OUTGOING_FRIEND_REQUEST_LIMIT = 104;
    OUTGOING_FRIEND_REQUEST_QUOTA = 105;
    DUPLICATED = 106;
    BANNED = 107;
    NOT_AN_INVITEE = 108;
    NOT_AN_OUTSIDER = 109;
    EMPTY_GROUP = 111;
    EXCEED_FOLLOW_LIMIT = 112;
    UNSUPPORTED_ACCOUNT_TYPE = 113;
    AGREEMENT_REQUIRED = 114;
    SHOULD_RETRY = 115;
    OVER_MAX_CHATS_PER_USER = 116;
    NOT_AVAILABLE_API = 117;
    INVALID_OTP = 118;
    MUST_REFRESH_V3_TOKEN = 119;
    ALREADY_EXPIRED = 120;
    USER_NOT_STICON_OWNER = 121;
    REFRESH_MEDIA_FLOW = 122;
    EXCEED_FOLLOWER_LIMIT = 123;
    INCOMPATIBLE_APP_TYPE = 124;
    NOT_PREMIUM = 125;
    BITMAX_ACCOUNT_EXIST = 126;
    MESSAGE_NOT_EDITABLE = 127;
    MESSAGE_NOT_EDITABLE_TIMELIMIT = 128;
    SCHEDULED_MESSAGE_TIMELIMIT = 129;
    SCHEDULED_MESSAGE_SERVER_TIMESLOT_LIMIT = 130;
    SCHEDULED_MESSAGE_USER_TOTAL_LIMIT = 131;
    SCHEDULED_MESSAGE_USER_TIMESLOT_LIMIT = 132;
    SCHEDULED_MESSAGE_UPDATE_TIMELIMIT = 133;
    SCHEDULED_MESSAGE_RESCHEDULE_TIMELIMIT = 134;
    NOT_LAB_ENABLED = 135;
}

enum F61_EnumC10204a0 {
    ALL = 0;
    BLOCK = 1;
    NOT_BLOCK = 2;
}

enum FriendRequestStatus {
    NONE = 0;
    AVAILABLE = 1;
    ALREADY_REQUESTED = 2;
    UNAVAILABLE = 3;
}

enum IdentityProvider {
    UNKNOWN = 0;
    LINE = 1;
    NAVER_KR = 2;
    LINE_PHONE = 3;
}

enum LN0_F0 {
    UNKNOWN = 0;
    INVALID_TARGET_USER = 1;
    AGE_VALIDATION = 2;
    TOO_MANY_FRIENDS = 3;
    TOO_MANY_REQUESTS = 4;
    MALFORMED_REQUEST = 5;
    TRACKING_META_QRCODE_FAVORED = 6;
}

enum LN0_X0 {
    USER = 1;
    BOT = 2;
}

enum MIDType {
    USER = 0;
    ROOM = 1;
    GROUP = 2;
    SQUARE = 3;
    SQUARE_CHAT = 4;
    SQUARE_MEMBER = 5;
    BOT = 6;
    SQUARE_THREAD = 7;
}

enum MessageReactionType {
    ALL = 0;
    UNDO = 1;
    NICE = 2;
    LOVE = 3;
    FUN = 4;
    AMAZING = 5;
    SAD = 6;
    OMG = 7;
}

enum OpType {
    END_OF_OPERATION = 0;
    UPDATE_PROFILE = 1;
    NOTIFIED_UPDATE_PROFILE = 2;
    REGISTER_USERID = 3;
    ADD_CONTACT = 4;
    NOTIFIED_ADD_CONTACT = 5;
    BLOCK_CONTACT = 6;
    UNBLOCK_CONTACT = 7;
    NOTIFIED_RECOMMEND_CONTACT = 8;
    CREATE_GROUP = 9;
    UPDATE_GROUP = 10;
    NOTIFIED_UPDATE_GROUP = 11;
    INVITE_INTO_GROUP = 12;
    NOTIFIED_INVITE_INTO_GROUP = 13;
    LEAVE_GROUP = 14;
    NOTIFIED_LEAVE_GROUP = 15;
    ACCEPT_GROUP_INVITATION = 16;
    NOTIFIED_ACCEPT_GROUP_INVITATION = 17;
    KICKOUT_FROM_GROUP = 18;
    NOTIFIED_KICKOUT_FROM_GROUP = 19;
    CREATE_ROOM = 20;
    INVITE_INTO_ROOM = 21;
    NOTIFIED_INVITE_INTO_ROOM = 22;
    LEAVE_ROOM = 23;
    NOTIFIED_LEAVE_ROOM = 24;
    SEND_MESSAGE = 25;
    RECEIVE_MESSAGE = 26;
    SEND_MESSAGE_RECEIPT = 27;
    RECEIVE_MESSAGE_RECEIPT = 28;
    SEND_CONTENT_RECEIPT = 29;
    RECEIVE_ANNOUNCEMENT = 30;
    CANCEL_INVITATION_GROUP = 31;
    NOTIFIED_CANCEL_INVITATION_GROUP = 32;
    NOTIFIED_UNREGISTER_USER = 33;
    REJECT_GROUP_INVITATION = 34;
    NOTIFIED_REJECT_GROUP_INVITATION = 35;
    UPDATE_SETTINGS = 36;
    NOTIFIED_REGISTER_USER = 37;
    INVITE_VIA_EMAIL = 38;
    NOTIFIED_REQUEST_RECOVERY = 39;
    SEND_CHAT_CHECKED = 40;
    SEND_CHAT_REMOVED = 41;
    NOTIFIED_FORCE_SYNC = 42;
    SEND_CONTENT = 43;
    SEND_MESSAGE_MYHOME = 44;
    NOTIFIED_UPDATE_CONTENT_PREVIEW = 45;
    REMOVE_ALL_MESSAGES = 46;
    NOTIFIED_UPDATE_PURCHASES = 47;
    DUMMY = 48;
    UPDATE_CONTACT = 49;
    NOTIFIED_RECEIVED_CALL = 50;
    CANCEL_CALL = 51;
    NOTIFIED_REDIRECT = 52;
    NOTIFIED_CHANNEL_SYNC = 53;
    FAILED_SEND_MESSAGE = 54;
    NOTIFIED_READ_MESSAGE = 55;
    FAILED_EMAIL_CONFIRMATION = 56;
    NOTIFIED_CHAT_CONTENT = 58;
    NOTIFIED_PUSH_NOTICENTER_ITEM = 59;
    NOTIFIED_JOIN_CHAT = 60;
    NOTIFIED_LEAVE_CHAT = 61;
    NOTIFIED_TYPING = 62;
    FRIEND_REQUEST_ACCEPTED = 63;
    DESTROY_MESSAGE = 64;
    NOTIFIED_DESTROY_MESSAGE = 65;
    UPDATE_PUBLICKEYCHAIN = 66;
    NOTIFIED_UPDATE_PUBLICKEYCHAIN = 67;
    NOTIFIED_BLOCK_CONTACT = 68;
    NOTIFIED_UNBLOCK_CONTACT = 69;
    UPDATE_GROUPPREFERENCE = 70;
    NOTIFIED_PAYMENT_EVENT = 71;
    REGISTER_E2EE_PUBLICKEY = 72;
    NOTIFIED_E2EE_KEY_EXCHANGE_REQ = 73;
    NOTIFIED_E2EE_KEY_EXCHANGE_RESP = 74;
    NOTIFIED_E2EE_MESSAGE_RESEND_REQ = 75;
    NOTIFIED_E2EE_MESSAGE_RESEND_RESP = 76;
    NOTIFIED_E2EE_KEY_UPDATE = 77;
    NOTIFIED_BUDDY_UPDATE_PROFILE = 78;
    NOTIFIED_UPDATE_LINEAT_TABS = 79;
    UPDATE_ROOM = 80;
    NOTIFIED_BEACON_DETECTED = 81;
    UPDATE_EXTENDED_PROFILE = 82;
    ADD_FOLLOW = 83;
    NOTIFIED_ADD_FOLLOW = 84;
    DELETE_FOLLOW = 85;
    NOTIFIED_DELETE_FOLLOW = 86;
    UPDATE_TIMELINE_SETTINGS = 87;
    NOTIFIED_FRIEND_REQUEST = 88;
    UPDATE_RINGBACK_TONE = 89;
    NOTIFIED_POSTBACK = 90;
    RECEIVE_READ_WATERMARK = 91;
    NOTIFIED_MESSAGE_DELIVERED = 92;
    NOTIFIED_UPDATE_CHAT_BAR = 93;
    NOTIFIED_CHATAPP_INSTALLED = 94;
    NOTIFIED_CHATAPP_UPDATED = 95;
    NOTIFIED_CHATAPP_NEW_MARK = 96;
    NOTIFIED_CHATAPP_DELETED = 97;
    NOTIFIED_CHATAPP_SYNC = 98;
    NOTIFIED_UPDATE_MESSAGE = 99;
    UPDATE_CHATROOMBGM = 100;
    NOTIFIED_UPDATE_CHATROOMBGM = 101;
    UPDATE_RINGTONE = 102;
    UPDATE_USER_SETTINGS = 118;
    NOTIFIED_UPDATE_STATUS_BAR = 119;
    CREATE_CHAT = 120;
    UPDATE_CHAT = 121;
    NOTIFIED_UPDATE_CHAT = 122;
    INVITE_INTO_CHAT = 123;
    NOTIFIED_INVITE_INTO_CHAT = 124;
    CANCEL_CHAT_INVITATION = 125;
    NOTIFIED_CANCEL_CHAT_INVITATION = 126;
    DELETE_SELF_FROM_CHAT = 127;
    NOTIFIED_DELETE_SELF_FROM_CHAT = 128;
    ACCEPT_CHAT_INVITATION = 129;
    NOTIFIED_ACCEPT_CHAT_INVITATION = 130;
    REJECT_CHAT_INVITATION = 131;
    DELETE_OTHER_FROM_CHAT = 132;
    NOTIFIED_DELETE_OTHER_FROM_CHAT = 133;
    NOTIFIED_CONTACT_CALENDAR_EVENT = 134;
    NOTIFIED_CONTACT_CALENDAR_EVENT_ALL = 135;
    UPDATE_THINGS_OPERATIONS = 136;
    SEND_CHAT_HIDDEN = 137;
    CHAT_META_SYNC_ALL = 138;
    SEND_REACTION = 139;
    NOTIFIED_SEND_REACTION = 140;
    NOTIFIED_UPDATE_PROFILE_CONTENT = 141;
    FAILED_DELIVERY_MESSAGE = 142;
    SEND_ENCRYPTED_E2EE_KEY_REQUESTED = 143;
    CHANNEL_PAAK_AUTHENTICATION_REQUESTED = 144;
    UPDATE_PIN_STATE = 145;
    NOTIFIED_PREMIUMBACKUP_STATE_CHANGED = 146;
    CREATE_MULTI_PROFILE = 147;
    MULTI_PROFILE_STATUS_CHANGED = 148;
    DELETE_MULTI_PROFILE = 149;
    UPDATE_PROFILE_MAPPING = 150;
    DELETE_PROFILE_MAPPING = 151;
    NOTIFIED_DESTROY_NOTICENTER_PUSH = 152;
    FORCE_KEY_BACKUP_HEADER_VALIDATION = 153;
    NOTIFIED_GCS_REACTION = 154;
    UPDATE_MESSAGE_REQUEST_BOX = 155;
    NOTIFIED_UPDATE_MESSAGE_REQUEST_BOX = 156;
    NOTIFIED_GCS_REFRESH_CONTENT = 157;
    EDIT_MESSAGE = 158;
    NOTIFIED_EDIT_MESSAGE = 159;
    UPDATE_SERVICE_CHAT = 160;
    MARK_SERVICE_CHAT_AS_READ = 161;
    UPDATE_SERVICE_CHAT_NOTIFICATION_TEXT = 162;
    ADD_SCHEDULED_MESSAGE = 163;
    UPDATE_SCHEDULED_MESSAGE = 164;
    DELETE_SCHEDULED_MESSAGE = 165;
    E2EE_REENCRYPT_SCHEDULED_MESSAGE = 166;
    SEND_FAILED_SCHEDULED_MESSAGE = 167;
    SEND_SUCCEEDED_SCHEDULED_MESSAGE = 168;
    LINE_AUTH_NOTIFICATION = 169;
    NOTIFIED_GCS_CONSUMABLE_BADGE = 170;
}

enum P70_g {
    INVALID_REQUEST = 1000;
    RETRY_REQUIRED = 1001;
}

enum Pb1_B {
    SIRI = 1;
    GOOGLE_ASSISTANT = 2;
    OS_SHARE = 3;
}

enum Pb1_D6 {
    GOOGLE = 0;
    BAIDU = 1;
    FOURSQUARE = 2;
    YAHOOJAPAN = 3;
    KINGWAY = 4;
}

enum Pb1_E7 {
    UNKNOWN = 0;
    TALK = 1;
    SQUARE = 2;
}

enum Pb1_EnumC13015h6 {
    FORWARD = 0;
    AUTO_REPLY = 1;
    SUBORDINATE = 2;
    REPLY = 3;
}

enum Pb1_EnumC13050k {
    UNKNOWN = 0;
    IOS_REDUCED_ACCURACY = 1;
    IOS_FULL_ACCURACY = 2;
    AOS_PRECISE_LOCATION = 3;
    AOS_APPROXIMATE_LOCATION = 4;
}

enum Pb1_EnumC13082m3 {
    SHOW = 0;
    HIDE = 1;
}

enum Pb1_EnumC13127p6 {
    NORMAL = 0;
    ALERT_DISABLED = 1;
    ALWAYS = 2;
}

enum Pb1_EnumC13151r3 {
    ONEWAY = 0;
    BOTH = 1;
    NOT_REGISTERED = 2;
}

enum Pb1_EnumC13209v5 {
    DUMMY = 0;
    NOTICE = 1;
    MORETAB = 2;
    STICKERSHOP = 3;
    CHANNEL = 4;
    DENY_KEYWORD = 5;
    CONNECTIONINFO = 6;
    BUDDY = 7;
    TIMELINEINFO = 8;
    THEMESHOP = 9;
    CALLRATE = 10;
    CONFIGURATION = 11;
    STICONSHOP = 12;
    SUGGESTDICTIONARY = 13;
    SUGGESTSETTINGS = 14;
    USERSETTINGS = 15;
    ANALYTICSINFO = 16;
    SEARCHPOPULARKEYWORD = 17;
    SEARCHNOTICE = 18;
    TIMELINE = 19;
    SEARCHPOPULARCATEGORY = 20;
    EXTENDEDPROFILE = 21;
    SEASONALMARKETING = 22;
    NEWSTAB = 23;
    SUGGESTDICTIONARYV2 = 24;
    CHATAPPSYNC = 25;
    AGREEMENTS = 26;
    INSTANTNEWS = 27;
    EMOJI_MAPPING = 28;
    SEARCHBARKEYWORDS = 29;
    SHOPPING = 30;
    CHAT_EFFECT_BACKGROUND = 31;
    CHAT_EFFECT_KEYWORD = 32;
    SEARCHINDEX = 33;
    HUBTAB = 34;
    PAY_RULE_UPDATED = 35;
    SMARTCH = 36;
    HOME_SERVICE_LIST = 37;
    TIMELINESTORY = 38;
    WALLET_TAB = 39;
    POD_TAB = 40;
    HOME_SAFETY_CHECK = 41;
    HOME_SEASONAL_EFFECT = 42;
    OPENCHAT_MAIN = 43;
    CHAT_EFFECT_CONTENT_METADATA_TAG = 44;
    VOOM_LIVE_STATE_CHANGED = 45;
    PROFILE_STUDIO_N_BADGE = 46;
    LYP_FONT = 47;
    TIMELINESTORY_OA = 48;
    TRAVEL = 49;
    PORTALTAB_GNB_DOT = 50;
    NEWS_ROW_TAB = 51;
    GCS_REFRESH = 52;
    GCS_REFRESH_ALL = 53;
    ASSET_META_POPUP = 54;
    AI_FRIENDS = 55;
    COMMERCE_TW_TAB = 56;
    PREMIUM_PRODUCT_DEFINITION = 57;
    DATAMODE = 58;
    GCS_CONSUMABLE_BADGE = 59;
}

enum Pb1_F4 {
    INCOMING = 1;
    OUTGOING = 2;
}

enum Pb1_G4 {
    TIMELINE = 1;
    NEARBY = 2;
    SQUARE = 3;
}

enum Pb1_I6 {
    NEVER_SHOW = 0;
    ONE_WAY = 1;
    MUTUAL = 2;
}

enum Pb1_J4 {
    OTHER = 0;
    INITIALIZATION = 1;
    PERIODIC_SYNC = 2;
    MANUAL_SYNC = 3;
    LOCAL_DB_CORRUPTED = 4;
}

enum Pb1_M6 {
    OWNER = 0;
    FRIEND = 1;
}

enum Pb1_N6 {
    NFT = 1;
    AVATAR = 2;
    SNOW = 3;
    ARCZ = 4;
    FRENZ = 5;
}

enum Pb1_O6 {
    DEFAULT = 1;
    MULTI_PROFILE = 2;
}

enum Pb1_S7 {
    NONE = 1;
    ALL = 2;
}

enum Pb1_V7 {
    UNSPECIFIED = 0;
    UNKNOWN = 1;
    INITIALIZATION = 2;
    OPERATION = 3;
    FULL_SYNC = 4;
    AUTO_REPAIR = 5;
    MANUAL_REPAIR = 6;
    INTERNAL = 7;
    USER_INITIATED = 8;
    PREMIUM_BACKUP_RESTORE = 9;
}

enum Pb1_W2 {
    ANYONE_IN_CHAT = 0;
    CREATOR_ONLY = 1;
    NO_ONE = 2;
}

enum Pb1_X2 {
    MESSAGE = 0;
    NOTE = 1;
    CHANNEL = 2;
}

enum Pb1_Z2 {
    GROUP = 0;
    ROOM = 1;
    PEER = 2;
}

enum Pb1_gd {
    OVER = 1;
    UNDER = 2;
    UNDEFINED = 3;
}

enum SettingsAttributeEx {
    NOTIFICATION_ENABLE = 0;
    NOTIFICATION_MUTE_EXPIRATION = 1;
    NOTIFICATION_NEW_MESSAGE = 2;
    NOTIFICATION_GROUP_INVITATION = 3;
    NOTIFICATION_SHOW_MESSAGE = 4;
    NOTIFICATION_INCOMING_CALL = 5;
    PRIVACY_SYNC_CONTACTS = 6;
    PRIVACY_SEARCH_BY_PHONE_NUMBER = 7;
    NOTIFICATION_SOUND_MESSAGE = 8;
    NOTIFICATION_SOUND_GROUP = 9;
    CONTACT_MY_TICKET = 10;
    IDENTITY_PROVIDER = 11;
    IDENTITY_IDENTIFIER = 12;
    PRIVACY_SEARCH_BY_USERID = 13;
    PRIVACY_SEARCH_BY_EMAIL = 14;
    PREFERENCE_LOCALE = 15;
    NOTIFICATION_DISABLED_WITH_SUB = 16;
    NOTIFICATION_PAYMENT = 17;
    SECURITY_CENTER_SETTINGS = 18;
    SNS_ACCOUNT = 19;
    PHONE_REGISTRATION = 20;
    PRIVACY_ALLOW_SECONDARY_DEVICE_LOGIN = 21;
    CUSTOM_MODE = 22;
    PRIVACY_PROFILE_IMAGE_POST_TO_MYHOME = 23;
    EMAIL_CONFIRMATION_STATUS = 24;
    PRIVACY_RECV_MESSAGES_FROM_NOT_FRIEND = 25;
    PRIVACY_AGREE_USE_LINECOIN_TO_PAIDCALL = 26;
    PRIVACY_AGREE_USE_PAIDCALL = 27;
    ACCOUNT_MIGRATION_PINCODE = 28;
    ENFORCED_INPUT_ACCOUNT_MIGRATION_PINCODE = 29;
    PRIVACY_ALLOW_FRIEND_REQUEST = 30;
    PWLESS_PRIMARY_CREDENTIAL_REGISTRATION = 31;
    ALLOWED_TO_CONNECT_EAP_ACCOUNT = 32;
    E2EE_ENABLE = 33;
    HITOKOTO_BACKUP_REQUESTED = 34;
    PRIVACY_PROFILE_MUSIC_POST_TO_MYHOME = 35;
    CONTACT_ALLOW_FOLLOWING = 36;
    PRIVACY_ALLOW_NEARBY = 37;
    AGREEMENT_NEARBY = 38;
    AGREEMENT_SQUARE = 39;
    NOTIFICATION_MENTION = 40;
    ALLOW_UNREGISTRATION_SECONDARY_DEVICE = 41;
    AGREEMENT_BOT_USE = 42;
    AGREEMENT_SHAKE_FUNCTION = 43;
    AGREEMENT_MOBILE_CONTACT_NAME = 44;
    NOTIFICATION_THUMBNAIL = 45;
    AGREEMENT_SOUND_TO_TEXT = 46;
    AGREEMENT_PRIVACY_POLICY_VERSION = 47;
    AGREEMENT_AD_BY_WEB_ACCESS = 48;
    AGREEMENT_PHONE_NUMBER_MATCHING = 49;
    AGREEMENT_COMMUNICATION_INFO = 50;
    PRIVACY_SHARE_PERSONAL_INFO_TO_FRIENDS = 51;
    AGREEMENT_THINGS_WIRELESS_COMMUNICATION = 52;
    AGREEMENT_GDPR = 53;
    PRIVACY_STATUS_MESSAGE_HISTORY = 54;
    AGREEMENT_PROVIDE_LOCATION = 55;
    AGREEMENT_BEACON = 56;
    PRIVACY_PROFILE_HISTORY = 57;
    AGREEMENT_CONTENTS_SUGGEST = 58;
    AGREEMENT_CONTENTS_SUGGEST_DATA_COLLECTION = 59;
    PRIVACY_AGE_RESULT = 60;
    PRIVACY_AGE_RESULT_RECEIVED = 61;
    AGREEMENT_OCR_IMAGE_COLLECTION = 62;
    PRIVACY_ALLOW_FOLLOW = 63;
    PRIVACY_SHOW_FOLLOW_LIST = 64;
    NOTIFICATION_BADGE_TALK_ONLY = 65;
    AGREEMENT_ICNA = 66;
    NOTIFICATION_REACTION = 67;
    AGREEMENT_MID = 68;
    HOME_NOTIFICATION_NEW_FRIEND = 69;
    HOME_NOTIFICATION_FAVORITE_FRIEND_UPDATE = 70;
    HOME_NOTIFICATION_GROUP_MEMBER_UPDATE = 71;
    HOME_NOTIFICATION_BIRTHDAY = 72;
    AGREEMENT_LINE_OUT_USE = 73;
    AGREEMENT_LINE_OUT_PROVIDE_INFO = 74;
    NOTIFICATION_SHOW_PROFILE_IMAGE = 75;
    AGREEMENT_PDPA = 76;
    AGREEMENT_LOCATION_VERSION = 77;
    ALLOWED_TO_SHOW_ZHD_PAGE = 78;
    AGREEMENT_SNOW_AI_AVATAR = 79;
    EAP_ONLY_ACCOUNT_TARGET_COUNTRY = 80;
    AGREEMENT_LYP_PREMIUM_ALBUM = 81;
    AGREEMENT_LYP_PREMIUM_ALBUM_VERSION = 82;
    AGREEMENT_ALBUM_USAGE_DATA = 83;
    AGREEMENT_ALBUM_USAGE_DATA_VERSION = 84;
    AGREEMENT_LYP_PREMIUM_BACKUP = 85;
    AGREEMENT_LYP_PREMIUM_BACKUP_VERSION = 86;
    AGREEMENT_OA_AI_ASSISTANT = 87;
    AGREEMENT_OA_AI_ASSISTANT_VERSION = 88;
    AGREEMENT_LYP_PREMIUM_MULTI_PROFILE = 89;
    AGREEMENT_LYP_PREMIUM_MULTI_PROFILE_VERSION = 90;
    AGREEMENT_PREMIUM_BACKUP_PREMIUM_TYPE = 91;
    AGREEMENT_PDP = 92;
    AGREEMENT_PREMIUM_ALBUM_PREMIUM_TYPE = 93;
    HOME_NOTIFICATION_NOTE_NOTE_LIKE = 94;
    HOME_NOTIFICATION_NOTE_COMMENT = 95;
    HOME_NOTIFICATION_NOTE_COMMENT_LIKE = 96;
    HOME_NOTIFICATION_NOTE_MENTION = 97;
    AGREEMENT_IN_APP_PURCHASE = 98;
    AGREEMENT_IN_APP_PURCHASE_VERSION = 99;
    HOME_NOTIFICATION_ALBUM_LIKE = 100;
    AGREEMENT_TRIGGER_MESSAGE = 101;
    AGREEMENT_LYP_PREMIUM_UNSEND = 102;
    AGREEMENT_LYP_PREMIUM_UNSEND_VERSION = 103;
    AGREEMENT_LYP_PREMIUM_MESSAGE_EDIT = 104;
    AGREEMENT_LYP_PREMIUM_MESSAGE_EDIT_VERSION = 105;
    NOTIFICATION_NOTE_REACTION = 106;
    NOTIFICATION_NOTE_COMMENT = 107;
    NOTIFICATION_NOTE_COMMENT_LIKE = 108;
    NOTIFICATION_NOTE_MENTION = 109;
    NOTIFICATION_ALBUM_LIKE = 110;
    PHONE_NUMBER_DELETE_ENABLE = 111;
    AGREEMENT_LYP_PREMIUM_MESSAGE_SCHEDULING = 112;
    AGREEMENT_LYP_PREMIUM_MESSAGE_SCHEDULING_VERSION = 113;
    SECURITY_CARD_REQUIRED = 114;
    AGREEMENT_LYP_PREMIUM_MESSAGE_SCHEDULING_PREMIUM_TYPE = 115;
    LAB_MESSAGE_EDIT = 116;
    LAB_FRIENDS_MANAGEMENT = 117;
    AGREEMENT_LYP_PREMIUM_MUTE_MESSAGE = 118;
    AGREEMENT_LYP_PREMIUM_MUTE_MESSAGE_VERSION = 119;
    AGREEMENT_LYP_PREMIUM_MUTE_MESSAGE_PREMIUM_TYPE = 120;
    LAB_MESSAGE_SCHEDULING = 121;
    HOME_NOTIFICATION_FEED_OPERATION_PROMOTION = 122;
    HOME_NOTIFICATION_FEED_OPERATION_TRENDING = 123;
    HOME_NOTIFICATION_NOTICE_OPERATION_GENERAL = 124;
    MANUAL_READ_RECEIPTS = 125;
    AGREEMENT_LYP_PREMIUM_BACKUP_REGION = 126;
    AGREEMENT_LYP_PREMIUM_ALBUM_REGION = 127;
    AGREEMENT_LYP_PREMIUM_MULTI_PROFILE_REGION = 128;
    AGREEMENT_LYP_PREMIUM_UNSEND_REGION = 129;
    AGREEMENT_LYP_PREMIUM_MESSAGE_EDIT_REGION = 130;
    AGREEMENT_LYP_PREMIUM_MESSAGE_SCHEDULING_REGION = 131;
    AGREEMENT_LYP_PREMIUM_MUTE_MESSAGE_REGION = 132;
}

enum do0_M {
    INTERNAL_SERVER_ERROR = 0;
    UNAUTHORIZED = 1;
    INVALID_REQUEST = 2;
    INVALID_STATE = 3;
    DEVICE_LIMIT_EXCEEDED = 4096;
    UNSUPPORTED_REGION = 4097;
}

enum h80_EnumC25645e {
    INTERNAL_ERROR = 0;
    ILLEGAL_ARGUMENT = 1;
    NOT_FOUND = 2;
    RETRY_LATER = 3;
    INVALID_CONTEXT = 100;
    NOT_SUPPORTED = 101;
}

enum j80_EnumC27228a {
    AUTHENTICATION_FAILED = 1;
    INVALID_STATE = 2;
    NOT_AUTHORIZED_DEVICE = 3;
    MUST_REFRESH_V3_TOKEN = 4;
}

enum q80_EnumC33651c {
    INTERNAL_ERROR = 0;
    ILLEGAL_ARGUMENT = 1;
    VERIFICATION_FAILED = 2;
    NOT_ALLOWED_QR_CODE_LOGIN = 3;
    VERIFICATION_NOTICE_FAILED = 4;
    RETRY_LATER = 5;
    INVALID_CONTEXT = 100;
    APP_UPGRADE_REQUIRED = 101;
}

struct AcceptChatInvitationByTicketRequest {
    1: i32 reqSeq;
    2: string chatMid;
    3: string ticketId;
}

struct AcceptChatInvitationRequest {
    1: i32 reqSeq;
    2: string chatMid;
}

struct AccessTokenRefreshException {
    1: P70_g errorCode;
    2: i64 reasonCode;
}

struct AddFriendByMidRequest {
    1: i32 reqSeq;
    2: string userMid;
    3: AddFriendTracking tracking;
}

struct AddFriendTracking {
    1: string reference;
    2: LN0_C11274d trackingMeta;
}

struct AddMetaByPhone {
    1: string phone;
}

struct AddMetaBySearchId {
    1: string searchId;
}

struct AddMetaByUserTicket {
    1: string ticket;
}

struct AddMetaChatNote {
    1: string chatMid;
}

struct AddMetaChatNoteMenu {
    1: string chatMid;
}

struct AddMetaGroupMemberList {
    1: string chatMid;
}

struct AddMetaGroupVideoCall {
    1: string chatMid;
}

struct AddMetaInvalid {
    1: string hint;
}

struct AddMetaMentionInChat {
    1: string chatMid;
    2: string messageId;
}

struct AddMetaProfileUndefined {
    1: string hint;
}

struct AddMetaSearchIdInUnifiedSearch {
    1: string searchId;
}

struct AddMetaShareContact {
    1: string messageId;
    2: string chatMid;
    3: string senderMid;
}

struct AddMetaStrangerCall {
    1: string messageId;
}

struct AddMetaStrangerMessage {
    1: string messageId;
    2: string chatMid;
}

struct AvatarProfile {
    1: string version;
    2: i64 updatedMillis;
    3: string thumbnail;
    4: bool usablePublicly;
}

struct BleNotificationReceivedTrigger {
    1: string serviceUuid;
    2: string characteristicUuid;
}

struct BotBlockDetail {
    3: bool deletedFromBlockList;
}

struct BotFriendDetail {
    1: i64 createdTime;
    4: i64 favoriteTime;
    6: bool hidden;
}

struct CancelReactionRequest {
    1: i32 reqSeq;
    2: i64 messageId;
}

struct Chat {
    1: Pb1_Z2 type;
    2: string chatMid;
    3: i64 createdTime;
    4: bool notificationDisabled;
    5: i64 favoriteTimestamp;
    6: string chatName;
    7: string picturePath;
    8: Pb1_C13208v4 extra;
}

struct ChatRoomAnnouncement {
    1: i64 announcementSeq;
    2: Pb1_X2 type;
    3: ChatRoomAnnouncementContents contents;
    4: string creatorMid;
    5: i64 createdTime;
    6: Pb1_W2 deletePermission;
}

struct ChatRoomAnnouncementContentMetadata {
    1: string replace;
    2: string sticonOwnership;
    3: string postNotificationMetadata;
}

struct ChatRoomAnnouncementContents {
    1: i32 displayFields;
    2: string text;
    3: string link;
    4: string thumbnail;
    5: ChatRoomAnnouncementContentMetadata contentMetadata;
}

struct ChatRoomBGM {
    1: string creatorMid;
    2: i64 createdTime;
    3: string chatRoomBGMInfo;
}

struct ConnectDeviceOperation {
    1: i64 connectionTimeoutMillis;
}

struct Contact {
    1: string mid;
    2: i64 createdTime;
    10: ContactType type;
    11: ContactStatus status;
    21: Pb1_EnumC13151r3 relation;
    22: string displayName;
    23: string phoneticName;
    24: string pictureStatus;
    25: string thumbnailUrl;
    26: string statusMessage;
    27: string displayNameOverridden;
    28: i64 favoriteTime;
    31: bool capableVoiceCall;
    32: bool capableVideoCall;
    33: bool capableMyhome;
    34: bool capableBuddy;
    35: i32 attributes;
    36: i64 settings;
    37: string picturePath;
    38: string recommendParams;
    39: FriendRequestStatus friendRequestStatus;
    40: string musicProfile;
    42: string videoProfile;
    43: map<string, string> statusMessageContentMetadata;
    44: AvatarProfile avatarProfile;
    45: string friendRingtone;
    46: string friendRingbackTone;
    47: bool nftProfile;
    48: Pb1_N6 pictureSource;
    49: string profileId;
    50: bool premiumBlocked;
    51: bool hiddenFromList;
}

struct ContactCalendarEvent {
    1: string id;
    2: Pb1_EnumC13082m3 state;
    3: i32 year;
    4: i32 month;
    5: i32 day;
}

struct ContactCalendarEvents {
    1: map<i32, ContactCalendarEvent> events;
}

struct CreateSessionResponse {
    1: string sessionId;
}

struct DeleteSelfFromChatRequest {
    1: i32 reqSeq;
    2: string chatMid;
    3: i64 lastSeenMessageDeliveredTime;
    4: string lastSeenMessageId;
    5: i64 lastMessageDeliveredTime;
    6: string lastMessageId;
}

struct E2EENegotiationResult {
    1: set<i32> allowedTypes;
    2: Pb1_C13097n4 publicKey;
    3: i32 specVersion;
}

struct ExcessiveRequestItemException {
    1: i32 max_size;
    2: string hint;
}

struct ExecuteOnetimeScenarioOperation {
    1: string connectionId;
    2: Scenario scenario;
}

struct ExtendedMessageBox {
    1: string id;
    2: MIDType midType;
    4: MessageBoxV2MessageId lastDeliveredMessageId;
    5: i64 lastSeenMessageId;
    6: i64 unreadCount;
    7: list<Message> lastMessages;
    8: i64 lastRemovedMessageId;
    9: i64 lastRemovedTime;
    10: i64 hiddenAtMessageId;
}

struct FetchOperationsRequest {
    1: string deviceId;
    2: i64 offsetFrom;
}

struct FetchOperationsResponse {
    1: list<ThingsOperation> operations;
    2: bool hasNext;
}

struct FriendRequest {
    1: string eMid;
    2: string mid;
    3: Pb1_F4 direction;
    4: Pb1_G4 method;
    5: string param;
    6: i64 timestamp;
    7: i64 seqId;
    10: string displayName;
    11: string picturePath;
    12: string pictureStatus;
}

struct FriendRequestsInfo {
    1: i32 totalIncomingCount;
    2: i32 totalOutgoingCount;
    3: list<FriendRequest> recentIncomings;
    4: list<FriendRequest> recentOutgoings;
    5: i32 totalIncomingLimit;
    6: i32 totalOutgoingLimit;
}

struct FullSyncResponse {
    1: set<i32> reasons;
    2: i64 nextRevision;
}

struct GattReadAction {
    1: string serviceUuid;
    2: string characteristicUuid;
}

struct GeolocationAccuracy {
    1: double radiusMeters;
    2: double radiusConfidence;
    3: double altitudeAccuracy;
    4: double velocityAccuracy;
    5: double bearingAccuracy;
    6: Pb1_EnumC13050k accuracyMode;
}

struct GetAllChatMidsRequest {
    1: bool withMemberChats;
    2: bool withInvitedChats;
}

struct GetAllChatMidsResponse {
    1: set<string> memberChatMids;
    2: set<string> invitedChatMids;
}

struct GetChatsRequest {
    1: list<string> chatMids;
    2: bool withMembers;
    3: bool withInvitees;
}

struct GetChatsResponse {
    1: list<Chat> chats;
}

struct GetContactCalendarEventResponse {
    1: string targetUserMid;
    2: LN0_X0 userType;
    3: ContactCalendarEvents ContactCalendarEvents;
    4: i64 snapshotTimeMillis;
}

struct GetContactCalendarEventTarget {
    1: string targetUserMid;
}

struct GetContactCalendarEventsRequest {
    1: list<GetContactCalendarEventTarget> targetUsers;
    2: Pb1_V7 syncReason;
    3: set<ContactCalendarEventType> requiredContactCalendarEvents;
}

struct GetContactCalendarEventsResponse {
    1: list<GetContactCalendarEventResponse> responses;
}

struct GetContactV3Response {
    1: string targetUserMid;
    2: LN0_X0 userType;
    3: TargetProfileDetail targetProfileDetail;
    4: LN0_Z friendDetail;
    5: LN0_V blockDetail;
    6: LN0_y0 recommendationDetail;
    7: NotificationSettingEntry notificationSettingEntry;
}

struct GetContactV3Target {
    1: string targetUserMid;
}

struct GetContactsV3Request {
    1: list<GetContactV3Target> targetUsers;
    2: Pb1_V7 syncReason;
    3: bool checkUserStatusStrictly;
}

struct GetContactsV3Response {
    1: list<GetContactV3Response> responses;
}

struct GetPreviousMessagesV2Request {
    1: string messageBoxId;
    2: MessageBoxV2MessageId endMessageId;
    3: i32 messagesCount;
    4: bool withReadCount;
    5: bool receivedOnly;
    6: i64 lastOpRevision;
}

struct GetUserFriendIdsRequest {
    1: string userPageToken;
    2: F61_EnumC10204a0 blockStatus;
}

struct GetUserFriendIdsResponse {
    1: set<string> userFriendMids;
    2: string nextUserPageToken;
}

struct GlobalEvent {
    1: Pb1_EnumC13209v5 type;
    2: i32 minDelayInMinutes;
    3: i32 maxDelayInMinutes;
    4: i64 createTimeMillis;
    5: bool maxDelayHardLimit;
}

struct GroupExtra {
    1: string creator;
    2: bool preventedJoinByTicket;
    3: string invitationTicket;
    4: map<string, i64> memberMids;
    5: map<string, i64> inviteeMids;
    6: bool addFriendDisabled;
    7: bool ticketDisabled;
    8: bool autoName;
    9: bool penalized;
}

struct LN0_A {
}

struct LN0_A0 {
}

struct LN0_B {
}

struct LN0_B0 {
}

struct LN0_C0 {
}

struct LN0_C11270b {
}

struct LN0_C11274d {
    1: AddMetaInvalid invalid;
    2: AddMetaByPhone byPhone;
    3: AddMetaBySearchId bySearchId;
    4: AddMetaByUserTicket byUserTicket;
    5: AddMetaGroupMemberList groupMemberList;
    6: LN0_P timelineCPF;
    7: LN0_L smartChannelCPF;
    8: LN0_G openchatCPF;
    9: LN0_C11282h beaconBanner;
    10: LN0_C11300q friendRecommendation;
    11: LN0_C11307u homeRecommendation;
    12: AddMetaShareContact shareContact;
    13: AddMetaStrangerMessage strangerMessage;
    14: AddMetaStrangerCall strangerCall;
    15: AddMetaMentionInChat mentionInChat;
    16: LN0_O timeline;
    17: LN0_Q unifiedSearch;
    18: LN0_C11313x lineLab;
    19: LN0_A lineToCall;
    20: AddMetaGroupVideoCall groupVideo;
    21: LN0_r friendRequest;
    22: LN0_C11315y liveViewer;
    23: LN0_C11316z lineThings;
    24: LN0_B mediaCapture;
    25: LN0_C11280g avatarOASetting;
    26: LN0_T urlScheme;
    27: LN0_C11276e addressBook;
    28: LN0_S unifiedSearchOATab;
    29: AddMetaProfileUndefined profileUndefined;
    30: LN0_F DEPRECATED_oaChatHeader;
    31: LN0_C11294n chatMenu;
    32: LN0_C11290l chatHeader;
    33: LN0_C11309v homeTabCPF;
    34: LN0_C11292m chatList;
    35: AddMetaChatNote chatNote;
    36: AddMetaChatNoteMenu chatNoteMenu;
    37: LN0_U walletTabCPF;
    38: LN0_E oaCall;
    39: AddMetaSearchIdInUnifiedSearch searchIdInUnifiedSearch;
    40: LN0_D newsDigestADCPF;
    41: LN0_C11278f albumCPF;
    42: LN0_H premiumAgreement;
}

struct LN0_C11276e {
}

struct LN0_C11278f {
}

struct LN0_C11280g {
}

struct LN0_C11282h {
}

struct LN0_C11290l {
}

struct LN0_C11292m {
}

struct LN0_C11294n {
}

struct LN0_C11300q {
}

struct LN0_C11307u {
}

struct LN0_C11308u0 {
}

struct LN0_C11309v {
}

struct LN0_C11310v0 {
}

struct LN0_C11312w0 {
}

struct LN0_C11313x {
}

struct LN0_C11315y {
}

struct LN0_C11316z {
}

struct LN0_D {
}

struct LN0_E {
}

struct LN0_F {
}

struct LN0_G {
}

struct LN0_H {
}

struct LN0_L {
}

struct LN0_O {
}

struct LN0_P {
}

struct LN0_Q {
}

struct LN0_S {
}

struct LN0_T {
}

struct LN0_U {
}

struct LN0_V {
    1: UserBlockDetail user;
    2: BotBlockDetail bot;
    3: LN0_C11308u0 notBlocked;
}

struct LN0_Z {
    1: UserFriendDetail user;
    2: BotFriendDetail bot;
    3: LN0_C11310v0 notFriend;
}

struct LN0_r {
}

struct LN0_y0 {
    1: RecommendationDetail recommendationDetail;
    2: LN0_C11312w0 notRecommended;
}

struct LN0_z0 {
    1: RecommendationReasonSharedChat sharedChat;
    2: LN0_C0 reverseFriendByUserId;
    3: LN0_B0 reverseFriendByQrCode;
    4: LN0_A0 reverseFriendByPhone;
}

struct Location {
    1: string title;
    2: string address;
    3: double latitude;
    4: double longitude;
    5: string phone;
    6: string categoryId;
    7: Pb1_D6 provider;
    8: GeolocationAccuracy accuracy;
    9: double altitudeMeters;
}

struct Message {
    1: string from;
    2: string to;
    3: MIDType toType;
    4: string id;
    5: i64 createdTime;
    6: i64 deliveredTime;
    10: string text;
    11: Location location;
    14: bool hasContent;
    15: ContentType contentType;
    17: string contentPreview;
    18: map<string, string> contentMetadata;
    19: byte sessionId;
    20: list<binary> chunks;
    21: string relatedMessageId;
    22: Pb1_EnumC13015h6 messageRelationType;
    23: i32 readCount;
    24: Pb1_E7 relatedMessageServiceCode;
    25: Pb1_B appExtensionType;
    27: list<Reaction> reactions;
    28: i64 updatedTime;
}

struct MessageBoxList {
    1: list<ExtendedMessageBox> messageBoxes;
    2: bool hasNext;
}

struct MessageBoxListRequest {
    1: string minChatId;
    2: string maxChatId;
    3: bool activeOnly;
    4: i32 messageBoxCountLimit;
    5: bool withUnreadCount;
    6: i32 lastMessagesPerMessageBoxCount;
    7: bool unreadOnly;
    8: i64 lastOpRevision;
}

struct MessageBoxV2MessageId {
    1: i64 deliveredTime;
    2: i64 messageId;
}

struct NotificationSetting {
    1: bool mute;
}

struct NotificationSettingEntry {
    1: NotificationSetting notificationSetting;
}

struct OperationResponse {
    1: list<Pb1_C13154r6> operations;
    2: bool hasMoreOps;
    3: TGlobalEvents globalEvents;
    4: TIndividualEvents individualEvents;
}

struct PartialFullSyncResponse {
    1: map<i32, i64> targetCategories;
}

struct Pb1_A6 {
}

struct Pb1_C12946c7 {
}

struct Pb1_C12980f {
}

struct Pb1_C13008h {
}

struct Pb1_C13097n4 {
    1: i32 version;
    2: i32 keyId;
    4: binary keyData;
    5: i64 createdTime;
}

struct Pb1_C13154r6 {
    1: i64 revision;
    2: i64 createdTime;
    3: OpType type;
    4: i32 reqSeq;
    5: string checksum;
    7: Pb1_EnumC13127p6 status;
    10: string param1;
    11: string param2;
    12: string param3;
    20: Message message;
}

struct Pb1_C13208v4 {
    1: GroupExtra groupExtra;
    2: Pb1_A6 peerExtra;
}

struct Pb1_O3 {
}

struct Pb1_U3 {
    1: i32 keyVersion;
    2: i32 groupKeyId;
    3: string creator;
    4: i32 creatorKeyId;
    5: string receiver;
    6: i32 receiverKeyId;
    7: string encryptedSharedKey;
    8: set<i32> allowedTypes;
    9: i32 specVersion;
}

struct Pb1_X7 {
    1: OperationResponse operationResponse;
    2: FullSyncResponse fullSyncResponse;
    3: PartialFullSyncResponse partialFullSyncResponse;
}

struct PrimaryQrCodeMigrationException {
    1: h80_EnumC25645e code;
    2: string errorMessage;
}

struct Profile {
    1: string mid;
    3: string userid;
    10: string phone;
    11: string email;
    12: string regionCode;
    20: string displayName;
    21: string phoneticName;
    22: string pictureStatus;
    23: string thumbnailUrl;
    24: string statusMessage;
    31: bool allowSearchByUserid;
    32: bool allowSearchByEmail;
    33: string picturePath;
    34: string musicProfile;
    35: string videoProfile;
    36: map<string, string> statusMessageContentMetadata;
    37: AvatarProfile avatarProfile;
    38: bool nftProfile;
    39: Pb1_N6 pictureSource;
    40: string profileId;
    41: Pb1_O6 profileType;
    42: i64 createdTimeMillis;
}

struct ProfileContent {
    1: string value;
    2: map<string, string> meta;
}

struct ReactRequest {
    1: i32 reqSeq;
    2: i64 messageId;
    3: ReactionType reactionType;
}

struct Reaction {
    1: string fromUserMid;
    2: i64 atMillis;
    3: ReactionType reactionType;
}

struct ReactionType {
    1: MessageReactionType predefinedReactionType;
}

struct RecommendationDetail {
    1: i64 createdTime;
    2: list<LN0_z0> reasons;
    4: bool hidden;
}

struct RecommendationReasonSharedChat {
    1: string chatMid;
}

struct RefreshAccessTokenRequest {
    1: string refreshToken;
}

struct RefreshAccessTokenResponse {
    1: string accessToken;
    2: i64 durationUntilRefreshInSec;
    3: RetryPolicy retryPolicy;
    4: i64 tokenIssueTimeEpochSec;
    5: string refreshToken;
}

struct RejectChatInvitationRequest {
    1: i32 reqSeq;
    2: string chatMid;
}

struct RejectedException {
    1: LN0_F0 rejectionReason;
    2: string hint;
}

struct RetryPolicy {
    1: i64 initialDelayInMillis;
    2: i64 maxDelayInMillis;
    3: double multiplier;
    4: double jitterRate;
}

struct RichString {
    1: string content;
    2: map<string, string> meta;
}

struct Scenario {
    1: string id;
    2: do0_I trigger;
    3: list<do0_C23141D> actions;
}

struct SecondaryQrCodeException {
    1: q80_EnumC33651c code;
    2: string alertMessage;
}

struct ServerFailureException {
    1: string hint;
}

struct Settings {
    10: bool notificationEnable;
    11: i64 notificationMuteExpiration;
    12: bool notificationNewMessage;
    13: bool notificationGroupInvitation;
    14: bool notificationShowMessage;
    15: bool notificationIncomingCall;
    16: string notificationSoundMessage;
    17: string notificationSoundGroup;
    18: bool notificationDisabledWithSub;
    19: bool notificationPayment;
    20: bool privacySyncContacts;
    21: bool privacySearchByPhoneNumber;
    22: bool privacySearchByUserid;
    23: bool privacySearchByEmail;
    24: bool privacyAllowSecondaryDeviceLogin;
    25: bool privacyProfileImagePostToMyhome;
    26: bool privacyReceiveMessagesFromNotFriend;
    27: bool privacyAgreeUseLineCoinToPaidCall;
    28: bool privacyAgreeUsePaidCall;
    29: bool privacyAllowFriendRequest;
    30: string contactMyTicket;
    40: IdentityProvider identityProvider;
    41: string identityIdentifier;
    42: map<i32, string> snsAccounts;
    43: bool phoneRegistration;
    44: EmailConfirmationStatus emailConfirmationStatus;
    45: AccountMigrationPincodeType accountMigrationPincodeType;
    46: bool enforcedInputAccountMigrationPincode;
    47: AccountMigrationPincodeType securityCenterSettingsType;
    48: bool allowUnregistrationSecondaryDevice;
    49: bool pwlessPrimaryCredentialRegistration;
    50: string preferenceLocale;
    60: map<i32, string> customModes;
    61: bool e2eeEnable;
    62: bool hitokotoBackupRequested;
    63: bool privacyProfileMusicPostToMyhome;
    65: bool privacyAllowNearby;
    66: i64 agreementNearbyTime;
    67: i64 agreementSquareTime;
    68: bool notificationMention;
    69: i64 botUseAgreementAcceptedAt;
    70: i64 agreementShakeFunction;
    71: i64 agreementMobileContactName;
    72: bool notificationThumbnail;
    73: i64 agreementSoundToText;
    74: string privacyPolicyVersion;
    75: i64 agreementAdByWebAccess;
    76: i64 agreementPhoneNumberMatching;
    77: i64 agreementCommunicationInfo;
    78: Pb1_I6 privacySharePersonalInfoToFriends;
    79: i64 agreementThingsWirelessCommunication;
    80: i64 agreementGdpr;
    81: Pb1_S7 privacyStatusMessageHistory;
    82: i64 agreementProvideLocation;
    83: i64 agreementBeacon;
    85: Pb1_M6 privacyAllowProfileHistory;
    86: i64 agreementContentsSuggest;
    87: i64 agreementContentsSuggestDataCollection;
    88: Pb1_gd privacyAgeResult;
    89: bool privacyAgeResultReceived;
    90: i64 agreementOcrImageCollection;
    91: bool privacyAllowFollow;
    92: bool privacyShowFollowList;
    93: bool notificationBadgeTalkOnly;
    94: i64 agreementIcna;
    95: bool notificationReaction;
    96: i64 agreementMid;
    97: bool homeNotificationNewFriend;
    98: bool homeNotificationFavoriteFriendUpdate;
    99: bool homeNotificationGroupMemberUpdate;
    100: bool homeNotificationBirthday;
    101: map<i32, bool> eapAllowedToConnect;
    102: i64 agreementLineOutUse;
    103: i64 agreementLineOutProvideInfo;
    104: bool notificationShowProfileImage;
    105: i64 agreementPdpa;
    106: string agreementLocationVersion;
    107: bool zhdPageAllowedToShow;
    108: i64 agreementSnowAiAvatar;
    109: bool eapOnlyAccountTargetCountry;
    110: i64 agreementLypPremiumAlbum;
    112: i64 agreementLypPremiumAlbumVersion;
    113: i64 agreementAlbumUsageData;
    114: i64 agreementAlbumUsageDataVersion;
    115: i64 agreementLypPremiumBackup;
    116: i64 agreementLypPremiumBackupVersion;
    117: i64 agreementOaAiAssistant;
    118: i64 agreementOaAiAssistantVersion;
    119: i64 agreementLypPremiumMultiProfile;
    120: i64 agreementLypPremiumMultiProfileVersion;
    121: string agreementPremiumBackupPremiumType;
    122: i64 agreementPdp;
    123: string agreementPremiumAlbumPremiumType;
    124: bool homeNotificationNoteNoteLike;
    125: bool homeNotificationNoteComment;
    126: bool homeNotificationNoteCommentLike;
    127: bool homeNotificationNoteMention;
    128: i64 agreementInAppPurchase;
    129: i64 agreementInAppPurchaseVersion;
    130: bool homeNotificationAlbumLike;
    131: i64 agreementTriggerMessage;
    132: i64 agreementLypPremiumUnsend;
    133: i64 agreementLypPremiumUnsendVersion;
    134: i64 agreementLypPremiumMessageEdit;
    135: i64 agreementLypPremiumMessageEditVersion;
    136: bool notificationNoteReaction;
    137: bool notificationNoteComment;
    138: bool notificationNoteCommentLike;
    139: bool notificationNoteMention;
    140: bool notificationAlbumLike;
    141: bool phoneNumberDeleteEnable;
    142: bool securityCardRequired;
    143: bool labMessageEdit;
    144: i64 agreementLypPremiumMessageScheduling;
    145: i64 agreementLypPremiumMessageSchedulingVersion;
    146: string agreementLypPremiumMessageSchedulingPremiumType;
    147: bool labPremiumFriendsManagement;
    148: i64 agreementLypPremiumMuteMessage;
    149: i64 agreementLypPremiumMuteMessageVersion;
    150: string agreementLypPremiumMuteMessagePremiumType;
    151: bool labMessageScheduling;
    152: bool homeNotificationFeedOperationPromotion;
    153: bool homeNotificationFeedOperationTrending;
    154: bool homeNotificationNoticeOperationGeneral;
    155: bool manualReadReceipts;
    156: string agreementLypPremiumBackupRegion;
    157: string agreementLypPremiumAlbumRegion;
    158: string agreementLypPremiumMultiProfileRegion;
    159: string agreementLypPremiumUnsendRegion;
    160: string agreementLypPremiumMessageEditRegion;
    161: string agreementLypPremiumMessageSchedulingRegion;
    162: string agreementLypPremiumMuteMessageRegion;
}

struct SleepAction {
    1: i64 sleepMillis;
}

struct StopNotificationAction {
    1: string serviceUuid;
    2: string characteristicUuid;
}

struct SyncRequest {
    1: i64 lastRevision;
    2: i32 count;
    3: i64 lastGlobalRevision;
    4: i64 lastIndividualRevision;
    5: Pb1_J4 fullSyncRequestReason;
    6: map<i32, i64> lastPartialFullSyncs;
}

struct TGlobalEvents {
    1: map<i32, GlobalEvent> events;
    2: i64 lastRevision;
}

struct TIndividualEvents {
    1: set<i32> events;
    2: i64 lastRevision;
}

struct TalkException {
    1: ErrorCode code;
    2: string reason;
    3: map<string, string> parameterMap;
}

struct TargetProfileDetail {
    1: i64 snapshotTimeMillis;
    2: string profileName;
    3: string picturePath;
    4: RichString statusMessage;
    5: string musicProfile;
    6: string videoProfile;
    7: AvatarProfile avatarProfile;
    8: Pb1_N6 pictureSource;
    9: string pictureStatus;
    10: string profileId;
    11: bool hiddenFromList;
}

struct ThingsException {
    1: do0_M code;
    2: string reason;
}

struct ThingsOperation {
    1: string deviceId;
    2: i64 offset;
    3: do0_C23138A action;
}

struct TokenAuthException {
    1: j80_EnumC27228a code;
    2: string reason;
}

struct UpdateProfileAttributesRequest {
    1: map<i32, ProfileContent> profileAttributes;
}

struct UserBlockDetail {
    3: bool deletedFromBlockList;
}

struct UserFriendDetail {
    1: i64 createdTime;
    3: string overriddenName;
    4: i64 favoriteTime;
    6: bool hidden;
    7: string ringtone;
    8: string ringbackTone;
}

struct VerifyQrCodeRequest {
    1: string authSessionId;
    2: map<string, string> metaData;
}

struct acceptChatInvitationByTicket_args {
    1: AcceptChatInvitationByTicketRequest request;
}

struct acceptChatInvitationByTicket_result {
    0: Pb1_C12980f success;
    1: TalkException e;
}

struct acceptChatInvitation_args {
    1: AcceptChatInvitationRequest request;
}

struct acceptChatInvitation_result {
    0: Pb1_C13008h success;
    1: TalkException e;
}

struct addFriendByMid_args {
    1: AddFriendByMidRequest request;
}

struct addFriendByMid_result {
    0: LN0_C11270b success;
    1: RejectedException be;
    2: ServerFailureException ce;
    3: TalkException te;
}

struct blockContact_args {
    1: i32 reqSeq;
    2: string id;
}

struct blockContact_result {
    1: TalkException e;
}

struct cancelReaction_args {
    1: CancelReactionRequest cancelReactionRequest;
}

struct cancelReaction_result {
    1: TalkException e;
}

struct createChatRoomAnnouncement_args {
    1: i32 reqSeq;
    2: string chatRoomMid;
    3: Pb1_X2 type;
    4: ChatRoomAnnouncementContents contents;
}

struct createChatRoomAnnouncement_result {
    0: ChatRoomAnnouncement success;
    1: TalkException e;
}

struct createSession_args {
    1: h80_C25643c request;
}

struct createSession_result {
    0: CreateSessionResponse success;
    1: PrimaryQrCodeMigrationException pqme;
    2: TokenAuthException tae;
}

struct deleteSelfFromChat_args {
    1: DeleteSelfFromChatRequest request;
}

struct deleteSelfFromChat_result {
    0: Pb1_O3 success;
    1: TalkException e;
}

struct do0_C23138A {
    1: ConnectDeviceOperation connectDevice;
    2: ExecuteOnetimeScenarioOperation executeOnetimeScenario;
}

struct do0_C23141D {
    1: GattReadAction gattRead;
    2: do0_C23158p gattWrite;
    3: SleepAction sleep;
    4: do0_C23153k disconnect;
    5: StopNotificationAction stopNotification;
}

struct do0_C23153k {
}

struct do0_C23158p {
    1: string serviceUuid;
    2: string characteristicUuid;
    3: string data;
}

struct do0_C23161t {
}

struct do0_I {
    1: do0_C23161t immediate;
    2: BleNotificationReceivedTrigger bleNotificationReceived;
}

struct fetchOperations_args {
    1: FetchOperationsRequest request;
}

struct fetchOperations_result {
    0: FetchOperationsResponse success;
    1: ThingsException e;
}

struct findAndAddContactsByPhone_args {
    1: i32 reqSeq;
    2: set<string> phones;
    3: string reference;
}

struct findAndAddContactsByPhone_result {
    0: map<string, Contact> success;
    1: TalkException e;
}

struct findAndAddContactsByUserid_args {
    1: i32 reqSeq;
    2: string searchId;
    3: string reference;
}

struct findAndAddContactsByUserid_result {
    0: map<string, Contact> success;
    1: TalkException e;
}

struct getAllChatMids_args {
    1: GetAllChatMidsRequest request;
    2: Pb1_V7 syncReason;
}

struct getAllChatMids_result {
    0: GetAllChatMidsResponse success;
    1: TalkException e;
}

struct getBlockedContactIds_args {
    1: Pb1_V7 syncReason;
}

struct getBlockedContactIds_result {
    0: list<string> success;
    1: TalkException e;
}

struct getChatRoomBGMs_args {
    2: set<string> chatRoomMids;
    3: Pb1_V7 syncReason;
}

struct getChatRoomBGMs_result {
    0: map<string, ChatRoomBGM> success;
    1: TalkException e;
}

struct getChats_args {
    1: GetChatsRequest request;
    2: Pb1_V7 syncReason;
}

struct getChats_result {
    0: GetChatsResponse success;
    1: TalkException e;
}

struct getContactCalendarEvents_args {
    1: GetContactCalendarEventsRequest request;
}

struct getContactCalendarEvents_result {
    0: GetContactCalendarEventsResponse success;
    1: RejectedException re;
    2: ServerFailureException sfe;
    3: TalkException te;
    4: ExcessiveRequestItemException ere;
}

struct getContactsV3_args {
    1: GetContactsV3Request request;
}

struct getContactsV3_result {
    0: GetContactsV3Response success;
    1: RejectedException be;
    2: ServerFailureException ce;
    3: TalkException te;
    4: ExcessiveRequestItemException ere;
}

struct getE2EEGroupSharedKey_args {
    2: i32 keyVersion;
    3: string chatMid;
    4: i32 groupKeyId;
}

struct getE2EEGroupSharedKey_result {
    0: Pb1_U3 success;
    1: TalkException e;
}

struct getE2EEPublicKey_args {
    2: string mid;
    3: i32 keyVersion;
    4: i32 keyId;
}

struct getE2EEPublicKey_result {
    0: Pb1_C13097n4 success;
    1: TalkException e;
}

struct getFriendRequests_args {
    1: Pb1_F4 direction;
    2: i64 lastSeenSeqId;
}

struct getFriendRequests_result {
    0: list<FriendRequest> success;
    1: TalkException e;
}

struct getLastE2EEGroupSharedKey_args {
    2: i32 keyVersion;
    3: string chatMid;
}

struct getLastE2EEGroupSharedKey_result {
    0: Pb1_U3 success;
    1: TalkException e;
}

struct getLastE2EEPublicKeys_args {
    2: string chatMid;
}

struct getLastE2EEPublicKeys_result {
    0: map<string, Pb1_C13097n4> success;
    1: TalkException e;
}

struct getMessageBoxes_args {
    2: MessageBoxListRequest messageBoxListRequest;
    3: Pb1_V7 syncReason;
}

struct getMessageBoxes_result {
    0: MessageBoxList success;
    1: TalkException e;
}

struct getPreviousMessagesV2WithRequest_args {
    2: GetPreviousMessagesV2Request request;
    3: Pb1_V7 syncReason;
}

struct getPreviousMessagesV2WithRequest_result {
    0: list<Message> success;
    1: TalkException e;
}

struct getProfile_args {
    1: Pb1_V7 syncReason;
}

struct getProfile_result {
    0: Profile success;
    1: TalkException e;
}

struct getRecentFriendRequests_args {
    1: Pb1_V7 syncReason;
}

struct getRecentFriendRequests_result {
    0: FriendRequestsInfo success;
    1: TalkException e;
}

struct getRecentMessagesV2_args {
    2: string messageBoxId;
    3: i32 messagesCount;
}

struct getRecentMessagesV2_result {
    0: list<Message> success;
    1: TalkException e;
}

struct getSettingsAttributes2_args {
    2: set<SettingsAttributeEx> attributesToRetrieve;
}

struct getSettingsAttributes2_result {
    0: Settings success;
    1: TalkException e;
}

struct getUserFriendIds_args {
    1: GetUserFriendIdsRequest request;
}

struct getUserFriendIds_result {
    0: GetUserFriendIdsResponse success;
    1: RejectedException re;
    2: ServerFailureException sfe;
    3: TalkException te;
}

struct h80_C25643c {
}

struct negotiateE2EEPublicKey_args {
    2: string mid;
}

struct negotiateE2EEPublicKey_result {
    0: E2EENegotiationResult success;
    1: TalkException e;
}

struct noop_args {
}

struct noop_result {
    1: TalkException e;
}

struct q80_s {
}

struct react_args {
    1: ReactRequest reactRequest;
}

struct react_result {
    1: TalkException e;
}

struct refresh_args {
    1: RefreshAccessTokenRequest request;
}

struct refresh_result {
    0: RefreshAccessTokenResponse success;
    1: AccessTokenRefreshException accessTokenRefreshException;
}

struct rejectChatInvitation_args {
    1: RejectChatInvitationRequest request;
}

struct rejectChatInvitation_result {
    0: Pb1_C12946c7 success;
    1: TalkException e;
}

struct sendChatChecked_args {
    1: i32 seq;
    2: string chatMid;
    3: string lastMessageId;
    4: byte sessionId;
}

struct sendChatChecked_result {
    1: TalkException e;
}

struct sendMessage_args {
    1: i32 seq;
    2: Message message;
}

struct sendMessage_result {
    0: Message success;
    1: TalkException e;
}

struct sync_args {
    1: SyncRequest request;
}

struct sync_result {
    0: Pb1_X7 success;
    1: TalkException e;
}

struct unblockContact_args {
    1: i32 reqSeq;
    2: string id;
    3: string reference;
}

struct unblockContact_result {
    1: TalkException e;
}

struct unsendMessage_args {
    1: i32 seq;
    2: string messageId;
}

struct unsendMessage_result {
    1: TalkException e;
}

struct updateProfileAttributes_args {
    1: i32 reqSeq;
    2: UpdateProfileAttributesRequest request;
}

struct updateProfileAttributes_result {
    1: TalkException e;
}

struct updateSettingsAttributes2_args {
    1: i32 reqSeq;
    3: Settings settings;
    4: set<SettingsAttributeEx> attributesToUpdate;
}

struct updateSettingsAttributes2_result {
    0: set<i32> success;
    1: TalkException e;
}

struct verifyQrCode_args {
    1: VerifyQrCodeRequest request;
}

struct verifyQrCode_result {
    0: q80_s success;
    1: SecondaryQrCodeException e;
}

// endpoint path: /S4
service TalkService {
    Profile getProfile(1: Pb1_V7 syncReason);
    void noop();
    GetAllChatMidsResponse getAllChatMids(1: GetAllChatMidsRequest request, 2: Pb1_V7 syncReason);
    GetChatsResponse getChats(1: GetChatsRequest request, 2: Pb1_V7 syncReason);
    MessageBoxList getMessageBoxes(2: MessageBoxListRequest messageBoxListRequest, 3: Pb1_V7 syncReason);
    Pb1_X7 sync(1: SyncRequest request);
    map<string, Contact> findAndAddContactsByUserid(1: i32 reqSeq, 2: string searchId, 3: string reference);
    map<string, Contact> findAndAddContactsByPhone(1: i32 reqSeq, 2: set<string> phones, 3: string reference);
    list<Message> getPreviousMessagesV2WithRequest(2: GetPreviousMessagesV2Request request, 3: Pb1_V7 syncReason);
    list<Message> getRecentMessagesV2(2: string messageBoxId, 3: i32 messagesCount);
    FetchOperationsResponse fetchOperations(1: FetchOperationsRequest request);
    Message sendMessage(1: i32 seq, 2: Message message);
    void react(1: ReactRequest reactRequest);
    void cancelReaction(1: CancelReactionRequest cancelReactionRequest);
    void unsendMessage(1: i32 seq, 2: string messageId);
    void sendChatChecked(1: i32 seq, 2: string chatMid, 3: string lastMessageId, 4: byte sessionId);
    Pb1_C13008h acceptChatInvitation(1: AcceptChatInvitationRequest request);
    Pb1_C12980f acceptChatInvitationByTicket(1: AcceptChatInvitationByTicketRequest request);
    Pb1_C12946c7 rejectChatInvitation(1: RejectChatInvitationRequest request);
    Pb1_O3 deleteSelfFromChat(1: DeleteSelfFromChatRequest request);
    Settings getSettingsAttributes2(2: set<SettingsAttributeEx> attributesToRetrieve);
    set<i32> updateSettingsAttributes2(1: i32 reqSeq, 3: Settings settings, 4: set<SettingsAttributeEx> attributesToUpdate);
    void updateProfileAttributes(1: i32 reqSeq, 2: UpdateProfileAttributesRequest request);
    map<string, ChatRoomBGM> getChatRoomBGMs(2: set<string> chatRoomMids, 3: Pb1_V7 syncReason);
    list<string> getBlockedContactIds(1: Pb1_V7 syncReason);
    void blockContact(1: i32 reqSeq, 2: string id);
    void unblockContact(1: i32 reqSeq, 2: string id, 3: string reference);
    ChatRoomAnnouncement createChatRoomAnnouncement(1: i32 reqSeq, 2: string chatRoomMid, 3: Pb1_X2 type, 4: ChatRoomAnnouncementContents contents);
    list<FriendRequest> getFriendRequests(1: Pb1_F4 direction, 2: i64 lastSeenSeqId);
    FriendRequestsInfo getRecentFriendRequests(1: Pb1_V7 syncReason);
    Pb1_C13097n4 getE2EEPublicKey(2: string mid, 3: i32 keyVersion, 4: i32 keyId);
    E2EENegotiationResult negotiateE2EEPublicKey(2: string mid);
    Pb1_U3 getE2EEGroupSharedKey(2: i32 keyVersion, 3: string chatMid, 4: i32 groupKeyId);
    Pb1_U3 getLastE2EEGroupSharedKey(2: i32 keyVersion, 3: string chatMid);
    map<string, Pb1_C13097n4> getLastE2EEPublicKeys(2: string chatMid);
}

// endpoint path: /RE4
service RelationService {
    GetContactsV3Response getContactsV3(1: GetContactsV3Request request);
    GetUserFriendIdsResponse getUserFriendIds(1: GetUserFriendIdsRequest request);
    GetContactCalendarEventsResponse getContactCalendarEvents(1: GetContactCalendarEventsRequest request);
    LN0_C11270b addFriendByMid(1: AddFriendByMidRequest request);
}

// endpoint path: /EXT/auth/tokenrefresh/v1
service AccessTokenRefreshService {
    RefreshAccessTokenResponse refresh(1: RefreshAccessTokenRequest request);
}

// endpoint path: /acct/lgn/sq/v1
service SecondaryQrCodeLoginService {
    CreateSessionResponse createSession(1: h80_C25643c request);
    q80_s verifyQrCode(1: VerifyQrCodeRequest request);
}
