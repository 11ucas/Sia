package app.sia.helper.protocol;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;

public final class Frame {
    public final int version;
    public final int type;
    public final int flags;
    public final int sessionId;
    public final int seq;
    public final byte[] payload;

    public Frame(int type, int flags, int sessionId, int seq, byte[] payload) {
        this.version = Protocol.VERSION;
        this.type = type;
        this.flags = flags;
        this.sessionId = sessionId;
        this.seq = seq;
        this.payload = payload == null ? new byte[0] : payload;
    }

    public static Frame read(InputStream in) throws IOException {
        byte[] header = new byte[Protocol.HEADER_LEN];
        Io.readFully(in, header, 0, header.length);
        if (header[0] != Protocol.MAGIC[0]
                || header[1] != Protocol.MAGIC[1]
                || header[2] != Protocol.MAGIC[2]
                || header[3] != Protocol.MAGIC[3]) {
            throw new ProtocolException("bad magic");
        }
        int version = Io.u8(header, 4);
        if (version != Protocol.VERSION) {
            throw new ProtocolException("unsupported version " + version);
        }
        int type = Io.u8(header, 5);
        int flags = Io.u16(header, 6);
        int sessionId = Io.u32(header, 8);
        int payloadLen = Io.u32(header, 12);
        int seq = Io.u32(header, 16);
        if (payloadLen < 0 || payloadLen > Protocol.MAX_PAYLOAD) {
            throw new ProtocolException("payload_len " + payloadLen);
        }
        byte[] payload = new byte[payloadLen];
        if (payloadLen > 0) {
            Io.readFully(in, payload, 0, payloadLen);
        }
        return new Frame(type, flags, sessionId, seq, payload);
    }

    public void write(OutputStream out) throws IOException {
        if (payload.length > Protocol.MAX_PAYLOAD) {
            throw new ProtocolException("payload too large: " + payload.length);
        }
        byte[] header = new byte[Protocol.HEADER_LEN];
        System.arraycopy(Protocol.MAGIC, 0, header, 0, 4);
        Io.putU8(header, 4, Protocol.VERSION);
        Io.putU8(header, 5, type);
        Io.putU16(header, 6, flags);
        Io.putU32(header, 8, sessionId);
        Io.putU32(header, 12, payload.length);
        Io.putU32(header, 16, seq);
        out.write(header);
        if (payload.length > 0) {
            out.write(payload);
        }
        out.flush();
    }
}
