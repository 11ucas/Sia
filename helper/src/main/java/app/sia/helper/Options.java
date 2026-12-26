package app.sia.helper;

public final class Options {
    public String jar = "/data/local/tmp/sia-helper.jar";
    public String tokenFile = "/data/local/tmp/sia-helper.token";
    public String readyFile = "/data/local/tmp/sia-helper.ready";
    public String pidFile = "/data/local/tmp/sia-helper.pid";
    public String logFile = "/data/local/tmp/sia-helper.log";
    public String tlsDir = "/data/local/tmp/sia-helper-tls";
    public String bind = "0.0.0.0";
    public int port = 0;

    public static Options parse(String[] args) {
        Options o = new Options();
        for (String arg : args) {
            if (arg.startsWith("--jar=")) {
                o.jar = arg.substring(6);
            } else if (arg.startsWith("--token-file=")) {
                o.tokenFile = arg.substring(13);
            } else if (arg.startsWith("--ready-file=")) {
                o.readyFile = arg.substring(13);
            } else if (arg.startsWith("--pid-file=")) {
                o.pidFile = arg.substring(11);
            } else if (arg.startsWith("--log-file=")) {
                o.logFile = arg.substring(11);
            } else if (arg.startsWith("--tls-dir=")) {
                o.tlsDir = arg.substring(10);
            } else if (arg.startsWith("--bind=")) {
                o.bind = arg.substring(7);
            } else if (arg.startsWith("--port=")) {
                o.port = Integer.parseInt(arg.substring(7));
            } else if ("--help".equals(arg)) {
                throw new IllegalArgumentException("usage: app.sia.helper.Main --token-file=... --ready-file=... --bind=0.0.0.0 --port=0");
            } else {
                throw new IllegalArgumentException("unknown argument: " + arg);
            }
        }
        return o;
    }
}
