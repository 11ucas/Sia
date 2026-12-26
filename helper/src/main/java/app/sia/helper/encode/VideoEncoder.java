package app.sia.helper.encode;

import android.media.MediaCodec;
import android.media.MediaCodecInfo;
import android.media.MediaCodecList;
import android.media.MediaFormat;
import android.os.Build;
import android.os.Bundle;
import android.view.Surface;

import app.sia.helper.Ln;
import app.sia.helper.protocol.Protocol;

import java.io.IOException;
import java.nio.ByteBuffer;
import java.util.concurrent.atomic.AtomicBoolean;

public final class VideoEncoder {
    public interface Callback {
        void onConfig(int codec, int width, int height, int dpi, byte[] annexB);

        void onFrame(long ptsUs, boolean keyframe, byte[] annexB);

        void onError(String message);
    }

    private final int codecId;
    private final String mime;
    private final int width;
    private final int height;
    private final int dpi;
    private final int bitrate;
    private final int maxFps;
    private final Callback callback;
    private final AtomicBoolean running = new AtomicBoolean(false);

    private MediaCodec codec;
    private Surface inputSurface;
    private Thread thread;
    private byte[] codecConfig = new byte[0];
    private boolean loggedFirstFrame;

    public VideoEncoder(int codecPref, boolean clientHevc, int width, int height, int dpi, int bitrate, int maxFps, Callback callback) {
        boolean wantHevc = codecPref == Protocol.CODEC_HEVC
                || (codecPref == 0 && clientHevc && hasHardwareEncoder("video/hevc"));
        if (wantHevc && hasEncoder("video/hevc")) {
            this.codecId = Protocol.CODEC_HEVC;
            this.mime = "video/hevc";
        } else {
            this.codecId = Protocol.CODEC_H264;
            this.mime = "video/avc";
        }
        this.width = width;
        this.height = height;
        this.dpi = dpi;
        this.bitrate = bitrate;
        this.maxFps = maxFps;
        this.callback = callback;
    }

    public int codecId() {
        return codecId;
    }

    public Surface start() throws IOException {
        codec = createCodec();
        MediaFormat format = MediaFormat.createVideoFormat(mime, width, height);
        format.setInteger(MediaFormat.KEY_BIT_RATE, bitrate);
        format.setInteger(MediaFormat.KEY_FRAME_RATE, maxFps > 0 ? maxFps : 60);
        format.setInteger(MediaFormat.KEY_COLOR_FORMAT, MediaCodecInfo.CodecCapabilities.COLOR_FormatSurface);
        format.setInteger(MediaFormat.KEY_I_FRAME_INTERVAL, 1);
        format.setLong(MediaFormat.KEY_REPEAT_PREVIOUS_FRAME_AFTER, 100_000);
        if (Build.VERSION.SDK_INT >= 23) {
            format.setInteger(MediaFormat.KEY_PRIORITY, 0);
        }
        if (Build.VERSION.SDK_INT >= 24) {
            format.setInteger(MediaFormat.KEY_COLOR_RANGE, MediaFormat.COLOR_RANGE_LIMITED);
        }
        if (Build.VERSION.SDK_INT >= 26) {
            format.setInteger(MediaFormat.KEY_LATENCY, 1);
        }
        format.setFloat("max-fps-to-encoder", maxFps > 0 ? maxFps : 60);
        codec.configure(format, null, null, MediaCodec.CONFIGURE_FLAG_ENCODE);
        inputSurface = codec.createInputSurface();
        codec.start();
        running.set(true);
        thread = new Thread(this::loop, "sia-video");
        thread.start();
        Ln.i("encoder started " + codec.getName() + " " + mime + " " + width + "x" + height);
        return inputSurface;
    }

    public void requestKeyframe() {
        if (codec == null) {
            return;
        }
        try {
            Bundle params = new Bundle();
            params.putInt(MediaCodec.PARAMETER_KEY_REQUEST_SYNC_FRAME, 0);
            codec.setParameters(params);
        } catch (Throwable t) {
            Ln.w("request keyframe failed: " + t.getMessage());
        }
    }

    public void stop() {
        running.set(false);
        if (codec != null) {
            try {
                codec.signalEndOfInputStream();
            } catch (Throwable ignored) {
            }
        }
        if (thread != null) {
            try {
                thread.join(1000);
            } catch (InterruptedException ignored) {
                Thread.currentThread().interrupt();
            }
        }
        if (codec != null) {
            try {
                codec.stop();
            } catch (Throwable ignored) {
            }
            try {
                codec.release();
            } catch (Throwable ignored) {
            }
            codec = null;
        }
        if (inputSurface != null) {
            inputSurface.release();
            inputSurface = null;
        }
    }

    private void loop() {
        android.os.Looper.prepare();
        MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
        try {
            while (running.get()) {
                int id = codec.dequeueOutputBuffer(info, 50_000);
                if (id == MediaCodec.INFO_TRY_AGAIN_LATER) {
                    continue;
                }
                if (id == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                    MediaFormat fmt = codec.getOutputFormat();
                    byte[] csd = concatCsd(fmt);
                    if (csd.length > 0) {
                        codecConfig = ensureAnnexB(csd);
                        Ln.i("encoder config from format bytes=" + codecConfig.length);
                        callback.onConfig(codecId, width, height, dpi, codecConfig);
                    }
                    continue;
                }
                if (id < 0) {
                    continue;
                }
                try {
                    ByteBuffer buf = codec.getOutputBuffer(id);
                    if (buf != null && info.size > 0) {
                        byte[] data = new byte[info.size];
                        buf.position(info.offset);
                        buf.get(data);
                        boolean config = (info.flags & MediaCodec.BUFFER_FLAG_CODEC_CONFIG) != 0;
                        boolean key = (info.flags & MediaCodec.BUFFER_FLAG_KEY_FRAME) != 0;
                        if (config) {
                            codecConfig = ensureAnnexB(data);
                            if (codecConfig.length > 0) {
                                Ln.i("encoder config from codec-config bytes=" + codecConfig.length);
                                callback.onConfig(codecId, width, height, dpi, codecConfig);
                            }
                        } else {
                            data = ensureAnnexB(data);
                            if (codecConfig.length == 0) {
                                codecConfig = extractParameterSets(data);
                            }
                            if (codecConfig.length > 0 && key) {
                                callback.onConfig(codecId, width, height, dpi, codecConfig);
                            }
                            if (key && codecConfig.length > 0 && extractParameterSets(data).length == 0) {
                                data = concat(codecConfig, data);
                            }
                            if (!loggedFirstFrame) {
                                loggedFirstFrame = true;
                                Ln.i("encoder first frame bytes=" + data.length + " key=" + key);
                            }
                            callback.onFrame(info.presentationTimeUs, key, data);
                        }
                    }
                    boolean eos = (info.flags & MediaCodec.BUFFER_FLAG_END_OF_STREAM) != 0;
                    codec.releaseOutputBuffer(id, false);
                    if (eos) {
                        break;
                    }
                } catch (Throwable t) {
                    try {
                        codec.releaseOutputBuffer(id, false);
                    } catch (Throwable ignored) {
                    }
                    throw t;
                }
            }
        } catch (Throwable t) {
            if (running.get()) {
                Ln.e("encoder loop failed", t);
                callback.onError(t.getMessage() == null ? t.getClass().getSimpleName() : t.getMessage());
            }
        }
    }

    private MediaCodec createCodec() throws IOException {
        String hw = findEncoder(mime, true);
        if (hw != null) {
            try {
                return MediaCodec.createByCodecName(hw);
            } catch (Throwable t) {
                Ln.w("hardware encoder " + hw + " failed: " + t.getMessage());
            }
        }
        return MediaCodec.createEncoderByType(mime);
    }

    public static boolean hasHardwareEncoder(String mime) {
        return findEncoder(mime, true) != null;
    }

    public static boolean hasEncoder(String mime) {
        return findEncoder(mime, false) != null;
    }

    private static String findEncoder(String mime, boolean hardwareOnly) {
        MediaCodecList list = new MediaCodecList(MediaCodecList.REGULAR_CODECS);
        String software = null;
        for (MediaCodecInfo info : list.getCodecInfos()) {
            if (!info.isEncoder()) {
                continue;
            }
            boolean match = false;
            for (String type : info.getSupportedTypes()) {
                if (mime.equalsIgnoreCase(type)) {
                    match = true;
                    break;
                }
            }
            if (!match) {
                continue;
            }
            String name = info.getName();
            boolean softwareName = name.startsWith("OMX.google.") || name.startsWith("c2.android.");
            if (!softwareName) {
                return name;
            }
            if (software == null) {
                software = name;
            }
        }
        return hardwareOnly ? null : software;
    }

    private static byte[] concatCsd(MediaFormat fmt) {
        ByteBuffer csd0 = fmt.getByteBuffer("csd-0");
        ByteBuffer csd1 = fmt.getByteBuffer("csd-1");
        ByteBuffer csd2 = fmt.getByteBuffer("csd-2");
        int n = sizeOf(csd0) + sizeOf(csd1) + sizeOf(csd2);
        byte[] out = new byte[n];
        int off = 0;
        off = copy(csd0, out, off);
        off = copy(csd1, out, off);
        copy(csd2, out, off);
        return ensureAnnexB(out);
    }

    private static byte[] ensureAnnexB(byte[] data) {
        if (data == null || data.length == 0) {
            return new byte[0];
        }
        if (startCode(data, 0) >= 0) {
            return data;
        }
        // Some encoders emit length-prefixed NALs in codec-config buffers.
        java.io.ByteArrayOutputStream out = new java.io.ByteArrayOutputStream();
        int i = 0;
        while (i + 4 <= data.length) {
            int n = ((data[i] & 0xff) << 24)
                    | ((data[i + 1] & 0xff) << 16)
                    | ((data[i + 2] & 0xff) << 8)
                    | (data[i + 3] & 0xff);
            if (n <= 0 || i + 4 + n > data.length) {
                return data;
            }
            out.write(0);
            out.write(0);
            out.write(0);
            out.write(1);
            out.write(data, i + 4, n);
            i += 4 + n;
        }
        return i == data.length ? out.toByteArray() : data;
    }

    private static int sizeOf(ByteBuffer b) {
        if (b == null) {
            return 0;
        }
        return b.duplicate().remaining();
    }

    private static byte[] extractParameterSets(byte[] annexB) {
        java.io.ByteArrayOutputStream out = new java.io.ByteArrayOutputStream();
        int i = 0;
        while (i + 4 < annexB.length) {
            int start = startCode(annexB, i);
            if (start < 0) {
                i++;
                continue;
            }
            int nalStart = start;
            int next = annexB.length;
            for (int j = start + 3; j + 3 < annexB.length; j++) {
                if (startCode(annexB, j) >= 0) {
                    next = j;
                    break;
                }
            }
            int header = annexB[start] == 0 && annexB[start + 1] == 0 && annexB[start + 2] == 1 ? start + 3 : start + 4;
            if (header < annexB.length) {
                int nalType = annexB[header] & 0x1f;
                if (nalType == 7 || nalType == 8) {
                    out.write(annexB, nalStart, next - nalStart);
                }
            }
            i = next;
        }
        return out.toByteArray();
    }

    private static byte[] concat(byte[] a, byte[] b) {
        byte[] out = new byte[a.length + b.length];
        System.arraycopy(a, 0, out, 0, a.length);
        System.arraycopy(b, 0, out, a.length, b.length);
        return out;
    }

    private static int startCode(byte[] data, int i) {
        if (i + 3 < data.length && data[i] == 0 && data[i + 1] == 0 && data[i + 2] == 1) {
            return i;
        }
        if (i + 4 < data.length && data[i] == 0 && data[i + 1] == 0 && data[i + 2] == 0 && data[i + 3] == 1) {
            return i;
        }
        return -1;
    }

    private static int copy(ByteBuffer b, byte[] out, int off) {
        if (b == null) {
            return off;
        }
        ByteBuffer dup = b.duplicate();
        int n = dup.remaining();
        dup.get(out, off, n);
        return off + n;
    }
}
