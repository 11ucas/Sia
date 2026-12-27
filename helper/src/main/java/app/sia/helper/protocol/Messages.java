package app.sia.helper.protocol;

import java.io.ByteArrayOutputStream;
import java.util.ArrayList;
import java.util.List;

public final class Messages {
    private Messages() {}

    public static final class Hello {
        public int protocolMin;
        public int protocolMax;
        public byte[] token;
        public String clientName;
        public int capabilityBits;
    }

    public static final class SessionInfo {
        public int sessionId;
        public int displayId;
        public int width;
        public int height;
        public int dpi;
        public String packageName;
    }

    public static final class AppEntry {
        public String packageName;
        public String label;
        public boolean system;
    }

    public static final class OpenSession {
        public int width;
        public int height;
        public int dpi;
        public int codecPref;
        public int videoBitrate;
        public int maxFps;
        public int flags;
        public int imePolicy;
        public String packageName;
    }

    public static Hello parseHello(byte[] p) throws ProtocolException {
        if (p.length < 2 + 2 + Protocol.TOKEN_LEN + 2 + 4) {
            throw new ProtocolException("HELLO too short");
        }
        Hello h = new Hello();
        h.protocolMin = Io.u16(p, 0);
        h.protocolMax = Io.u16(p, 2);
        h.token = new byte[Protocol.TOKEN_LEN];
        System.arraycopy(p, 4, h.token, 0, Protocol.TOKEN_LEN);
        int nameLen = Io.u16(p, 36);
        int off = 38;
        if (off + nameLen + 4 > p.length) {
            throw new ProtocolException("HELLO name truncated");
        }
        h.clientName = Io.utf8(p, off, nameLen);
        off += nameLen;
        h.capabilityBits = Io.u32(p, off);
        return h;
    }

    public static byte[] helloAck(
            int protocol,
            String helperVer,
            int androidSdk,
            int capabilityBits,
            List<SessionInfo> sessions) {
        byte[] ver = Io.utf8(helperVer);
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        writeU16(out, protocol);
        writeU16(out, ver.length);
        out.write(ver, 0, ver.length);
        writeU32(out, androidSdk);
        writeU32(out, capabilityBits);
        writeU16(out, sessions.size());
        for (SessionInfo s : sessions) {
            writeU32(out, s.sessionId);
            writeU32(out, s.displayId);
            writeU16(out, s.width);
            writeU16(out, s.height);
            writeU16(out, s.dpi);
            byte[] pkg = Io.utf8(s.packageName == null ? "" : s.packageName);
            writeU16(out, pkg.length);
            out.write(pkg, 0, pkg.length);
        }
        return out.toByteArray();
    }

    public static byte[] error(int code, String msg) {
        byte[] m = Io.utf8(msg == null ? "" : msg);
        byte[] p = new byte[4 + m.length];
        Io.putU16(p, 0, code);
        Io.putU16(p, 2, m.length);
        System.arraycopy(m, 0, p, 4, m.length);
        return p;
    }

    public static byte[] appList(List<AppEntry> apps) {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        writeU16(out, apps.size());
        for (AppEntry a : apps) {
            byte[] pkg = Io.utf8(a.packageName);
            byte[] label = Io.utf8(a.label == null ? a.packageName : a.label);
            writeU16(out, pkg.length);
            out.write(pkg, 0, pkg.length);
            writeU16(out, label.length);
            out.write(label, 0, label.length);
            out.write(a.system ? Protocol.APP_FLAG_SYSTEM : 0);
        }
        return out.toByteArray();
    }

    public static String parseGetAppIcon(byte[] p) throws ProtocolException {
        if (p.length < 2) {
            throw new ProtocolException("GET_APP_ICON too short");
        }
        int pkgLen = Io.u16(p, 0);
        if (2 + pkgLen > p.length) {
            throw new ProtocolException("GET_APP_ICON package truncated");
        }
        return Io.utf8(p, 2, pkgLen);
    }

    public static byte[] getAppIcon(String packageName) {
        byte[] pkg = Io.utf8(packageName == null ? "" : packageName);
        byte[] p = new byte[2 + pkg.length];
        Io.putU16(p, 0, pkg.length);
        System.arraycopy(pkg, 0, p, 2, pkg.length);
        return p;
    }

    public static byte[] appIcon(String packageName, byte[] png) {
        byte[] pkg = Io.utf8(packageName == null ? "" : packageName);
        byte[] icon = png == null ? new byte[0] : png;
        byte[] p = new byte[2 + pkg.length + 4 + icon.length];
        Io.putU16(p, 0, pkg.length);
        System.arraycopy(pkg, 0, p, 2, pkg.length);
        Io.putU32(p, 2 + pkg.length, icon.length);
        System.arraycopy(icon, 0, p, 6 + pkg.length, icon.length);
        return p;
    }

    public static List<AppEntry> parseAppList(byte[] p) throws ProtocolException {
        if (p.length < 2) {
            throw new ProtocolException("APP_LIST too short");
        }
        int count = Io.u16(p, 0);
        int off = 2;
        List<AppEntry> apps = new ArrayList<>();
        for (int i = 0; i < count; i++) {
            if (off + 2 > p.length) {
                throw new ProtocolException("APP_LIST truncated");
            }
            int pkgLen = Io.u16(p, off);
            off += 2;
            if (off + pkgLen + 2 > p.length) {
                throw new ProtocolException("APP_LIST package truncated");
            }
            AppEntry e = new AppEntry();
            e.packageName = Io.utf8(p, off, pkgLen);
            off += pkgLen;
            int labelLen = Io.u16(p, off);
            off += 2;
            if (off + labelLen + 1 > p.length) {
                throw new ProtocolException("APP_LIST label truncated");
            }
            e.label = Io.utf8(p, off, labelLen);
            off += labelLen;
            e.system = (Io.u8(p, off) & Protocol.APP_FLAG_SYSTEM) != 0;
            off += 1;
            apps.add(e);
        }
        return apps;
    }

    public static OpenSession parseOpenSession(byte[] p) throws ProtocolException {
        if (p.length < 2 + 2 + 2 + 1 + 4 + 1 + 1 + 1 + 2) {
            throw new ProtocolException("OPEN_SESSION too short");
        }
        OpenSession o = new OpenSession();
        o.width = Io.u16(p, 0);
        o.height = Io.u16(p, 2);
        o.dpi = Io.u16(p, 4);
        o.codecPref = Io.u8(p, 6);
        o.videoBitrate = Io.u32(p, 7);
        o.maxFps = Io.u8(p, 11);
        o.flags = Io.u8(p, 12);
        o.imePolicy = Io.u8(p, 13);
        int pkgLen = Io.u16(p, 14);
        if (16 + pkgLen > p.length) {
            throw new ProtocolException("OPEN_SESSION package truncated");
        }
        o.packageName = Io.utf8(p, 16, pkgLen);
        return o;
    }

    public static byte[] openSession(OpenSession o) {
        byte[] pkg = Io.utf8(o.packageName == null ? "" : o.packageName);
        byte[] p = new byte[16 + pkg.length];
        Io.putU16(p, 0, o.width);
        Io.putU16(p, 2, o.height);
        Io.putU16(p, 4, o.dpi);
        Io.putU8(p, 6, o.codecPref);
        Io.putU32(p, 7, o.videoBitrate);
        Io.putU8(p, 11, o.maxFps);
        Io.putU8(p, 12, o.flags);
        Io.putU8(p, 13, o.imePolicy);
        Io.putU16(p, 14, pkg.length);
        System.arraycopy(pkg, 0, p, 16, pkg.length);
        return p;
    }

    public static byte[] sessionOpened(int displayId, int width, int height, int dpi) {
        byte[] p = new byte[10];
        Io.putU32(p, 0, displayId);
        Io.putU16(p, 4, width);
        Io.putU16(p, 6, height);
        Io.putU16(p, 8, dpi);
        return p;
    }

    public static byte[] sessionClosed(int reason, String msg) {
        byte[] m = Io.utf8(msg == null ? "" : msg);
        byte[] p = new byte[3 + m.length];
        Io.putU8(p, 0, reason);
        Io.putU16(p, 1, m.length);
        System.arraycopy(m, 0, p, 3, m.length);
        return p;
    }

    public static byte[] videoConfig(int codec, int width, int height, int dpi, int rotation, int bitrate, byte[] config) {
        byte[] cfg = config == null ? new byte[0] : config;
        byte[] p = new byte[14 + cfg.length];
        Io.putU8(p, 0, codec);
        Io.putU16(p, 1, width);
        Io.putU16(p, 3, height);
        Io.putU16(p, 5, dpi);
        Io.putU8(p, 7, rotation);
        Io.putU32(p, 8, bitrate);
        Io.putU16(p, 12, cfg.length);
        System.arraycopy(cfg, 0, p, 14, cfg.length);
        return p;
    }

    public static byte[] videoFrame(long ptsUs, byte[] nal) {
        byte[] n = nal == null ? new byte[0] : nal;
        byte[] p = new byte[8 + n.length];
        Io.putU64(p, 0, ptsUs);
        System.arraycopy(n, 0, p, 8, n.length);
        return p;
    }

    public static byte[] displayEvent(int reason, int rotation, int width, int height, int dpi, String msg) {
        byte[] m = Io.utf8(msg == null ? "" : msg);
        byte[] p = new byte[10 + m.length];
        Io.putU8(p, 0, reason);
        Io.putU8(p, 1, rotation);
        Io.putU16(p, 2, width);
        Io.putU16(p, 4, height);
        Io.putU16(p, 6, dpi);
        Io.putU16(p, 8, m.length);
        System.arraycopy(m, 0, p, 10, m.length);
        return p;
    }

    public static byte[] hello(int protocolMin, int protocolMax, byte[] token, String clientName, int caps) {
        byte[] name = Io.utf8(clientName);
        byte[] p = new byte[2 + 2 + Protocol.TOKEN_LEN + 2 + name.length + 4];
        Io.putU16(p, 0, protocolMin);
        Io.putU16(p, 2, protocolMax);
        System.arraycopy(token, 0, p, 4, Protocol.TOKEN_LEN);
        Io.putU16(p, 36, name.length);
        System.arraycopy(name, 0, p, 38, name.length);
        Io.putU32(p, 38 + name.length, caps);
        return p;
    }

    private static void writeU16(ByteArrayOutputStream out, int v) {
        out.write((v >>> 8) & 0xff);
        out.write(v & 0xff);
    }

    private static void writeU32(ByteArrayOutputStream out, int v) {
        out.write((v >>> 24) & 0xff);
        out.write((v >>> 16) & 0xff);
        out.write((v >>> 8) & 0xff);
        out.write(v & 0xff);
    }
}
