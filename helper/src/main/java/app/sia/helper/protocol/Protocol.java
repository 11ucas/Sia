package app.sia.helper.protocol;

/**
 * SIA1 session protocol constants. Layouts follow helper-protocol.md.
 * Payloads that the design left unspecified are documented in helper/README.md.
 */
public final class Protocol {
    public static final byte[] MAGIC = {0x53, 0x49, 0x41, 0x31}; // "SIA1"
    public static final int VERSION = 1;
    public static final int HEADER_LEN = 20;
    public static final int MAX_PAYLOAD = 1_048_576;
    public static final int TOKEN_LEN = 32;
    public static final int HELPER_PROTOCOL = 1;
    public static final String HELPER_VERSION = "0.1.0";

    public static final int FLAG_KEYFRAME = 1;
    public static final int FLAG_CONFIG = 1 << 1;
    public static final int FLAG_END = 1 << 2;
    public static final int FLAG_IGNORE_UNKNOWN = 1 << 3;

    public static final int TYPE_HELLO = 0x01;
    public static final int TYPE_HELLO_ACK = 0x02;
    public static final int TYPE_PING = 0x03;
    public static final int TYPE_PONG = 0x04;
    public static final int TYPE_ERROR = 0x05;
    public static final int TYPE_GOODBYE = 0x06;
    public static final int TYPE_LIST_APPS = 0x07;
    public static final int TYPE_APP_LIST = 0x08;
    public static final int TYPE_OPEN_SESSION = 0x09;
    public static final int TYPE_SESSION_OPENED = 0x0A;
    public static final int TYPE_CLOSE_SESSION = 0x0B;
    public static final int TYPE_SESSION_CLOSED = 0x0C;
    public static final int TYPE_SET_AUDIO_FOCUS = 0x0D;
    public static final int TYPE_CLIPBOARD_SET = 0x0E;
    public static final int TYPE_CLIPBOARD_CHANGED = 0x0F;
    public static final int TYPE_CLIPBOARD_GET = 0x10;
    public static final int TYPE_GET_APP_ICON = 0x11;
    public static final int TYPE_APP_ICON = 0x12;
    public static final int TYPE_VIDEO_CONFIG = 0x20;
    public static final int TYPE_VIDEO_FRAME = 0x21;
    public static final int TYPE_AUDIO_CONFIG = 0x22;
    public static final int TYPE_AUDIO_FRAME = 0x23;
    public static final int TYPE_RESIZE = 0x24;
    public static final int TYPE_RESIZED = 0x25;
    public static final int TYPE_REQUEST_KEYFRAME = 0x26;
    public static final int TYPE_SET_VIDEO_BITRATE = 0x27;
    public static final int TYPE_SET_MAX_FPS = 0x28;
    public static final int TYPE_INPUT_TOUCH = 0x29;
    public static final int TYPE_INPUT_SCROLL = 0x2A;
    public static final int TYPE_INPUT_KEY = 0x2B;
    public static final int TYPE_INPUT_TEXT = 0x2C;
    public static final int TYPE_SET_IME_POLICY = 0x2D;
    public static final int TYPE_DISPLAY_EVENT = 0x2E;
    public static final int TYPE_SESSION_STATS = 0x2F;

    public static final int ERR_PROTOCOL = 1;
    public static final int ERR_TOKEN = 2;
    public static final int ERR_UNKNOWN_SESSION = 3;
    public static final int ERR_VD_FAILED = 4;
    public static final int ERR_START_APP = 5;
    public static final int ERR_ENCODER = 6;
    public static final int ERR_INJECT = 7;
    public static final int ERR_BAD_SIZE = 8;
    public static final int ERR_SESSION_LIMIT = 9;
    public static final int ERR_INTERNAL = 10;

    public static final int CAP_CLIENT_HEVC = 0x1;
    public static final int CAP_CLIENT_OPUS = 0x2;
    public static final int CAP_CLIENT_AAC = 0x4;
    public static final int CAP_CLIENT_CLIPBOARD = 0x8;
    public static final int CAP_CLIENT_MULTI = 0x10;

    public static final int CAP_HELPER_HEVC = 0x1;
    public static final int CAP_HELPER_TRUSTED_VD = 0x2;
    public static final int CAP_HELPER_PLAYBACK_AUDIO = 0x4;
    public static final int CAP_HELPER_IME_HIDE = 0x8;

    public static final int CODEC_H264 = 1;
    public static final int CODEC_HEVC = 2;

    public static final int OPEN_START_APP = 1;
    public static final int OPEN_MOVE_TO_DEFAULT = 1 << 1;
    public static final int OPEN_SYSTEM_DECOR = 1 << 2;

    public static final int APP_FLAG_SYSTEM = 1;

    public static final int DISPLAY_ROTATION = 1;
    public static final int DISPLAY_DENSITY = 2;
    public static final int DISPLAY_SECURE_BLOCKED = 3;
    public static final int DISPLAY_TASK_MOVED = 4;
    public static final int DISPLAY_IME_UNSUPPORTED = 5;

    public static final int CLOSE_CLIENT = 1;
    public static final int CLOSE_APP_EXITED = 2;
    public static final int CLOSE_GRACE = 3;
    public static final int CLOSE_DISPLAY_REMOVED = 4;

    public static final int MAX_SESSIONS = 4;
    public static final int DEFAULT_WIDTH = 1280;
    public static final int DEFAULT_HEIGHT = 800;
    public static final int DEFAULT_DPI = 240;
    public static final int DEFAULT_BITRATE = 8_000_000;

    private Protocol() {}
}
