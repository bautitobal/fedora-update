/* Exercise the production menu callback and shutdown over a D-Bus peer
 * connection carried by pipes, so no session bus or socket is required. */
#include "../internal/tray/bridge.c"
#include <gio/gunixinputstream.h>
#include <gio/gunixoutputstream.h>
#include <signal.h>
#include <sys/wait.h>
#include <unistd.h>

static GIOStream *pipe_stream(int input, int output) {
    GInputStream *in = g_unix_input_stream_new(input, TRUE);
    GOutputStream *out = g_unix_output_stream_new(output, TRUE);
    GIOStream *stream = g_simple_io_stream_new(in, out);
    g_object_unref(in);
    g_object_unref(out);
    return stream;
}
static gboolean anonymous_only(GDBusAuthObserver *observer, const char *mechanism, gpointer data) {
    return !strcmp(mechanism, "ANONYMOUS");
}
static GDBusConnection *connect_peer(GIOStream *stream, gboolean server) {
    GError *error = NULL;
    GDBusAuthObserver *observer = g_dbus_auth_observer_new();
    g_signal_connect(observer, "allow-mechanism", G_CALLBACK(anonymous_only), NULL);
    char *guid = server ? g_dbus_generate_guid() : NULL;
    GDBusConnectionFlags flags = server
        ? G_DBUS_CONNECTION_FLAGS_AUTHENTICATION_SERVER | G_DBUS_CONNECTION_FLAGS_AUTHENTICATION_ALLOW_ANONYMOUS | G_DBUS_CONNECTION_FLAGS_DELAY_MESSAGE_PROCESSING
        : G_DBUS_CONNECTION_FLAGS_AUTHENTICATION_CLIENT;
    GDBusConnection *bus = g_dbus_connection_new_sync(stream, guid, flags, observer, NULL, &error);
    g_assert_no_error(error);
    g_assert_nonnull(bus);
    g_dbus_connection_set_exit_on_close(bus, FALSE);
    g_free(guid);
    g_object_unref(observer);
    g_object_unref(stream);
    return bus;
}
static void serve_quit(int input, int output) {
    GError *error = NULL;
    FuTray *t = g_new0(FuTray, 1);
    g_queue_init(&t->actions);
    t->bus = connect_peer(pipe_stream(input, output), TRUE);
    t->menu_info = g_dbus_node_info_new_for_xml(menu_xml, &error);
    g_assert_no_error(error);
    t->menu_id = g_dbus_connection_register_object(t->bus, "/MenuBar", t->menu_info->interfaces[0], &vtable, t, NULL, &error);
    g_assert_no_error(error);
    g_assert_cmpuint(t->menu_id, !=, 0);
    g_dbus_connection_start_message_processing(t->bus);
    for (int i = 0; i < 500; i++) {
        if (fu_tray_poll(t) == 3) {
            fu_tray_free(t);
            // Mirror main's os.Exit: queued I/O gets no extra grace period.
            _exit(0);
        }
        g_usleep(1000);
    }
    _exit(2);
}
int main(int argc, char **argv) {
    int requests[2], replies[2];
    g_assert_cmpint(pipe(requests), ==, 0);
    g_assert_cmpint(pipe(replies), ==, 0);
    pid_t child = fork();
    g_assert_cmpint(child, >=, 0);
    if (!child) {
        close(requests[1]); close(replies[0]);
        serve_quit(requests[0], replies[1]);
    }
    close(requests[0]); close(replies[1]);
    GDBusConnection *client = connect_peer(pipe_stream(replies[0], requests[1]), FALSE);
    gboolean group = argc > 1 && !strcmp(argv[1], "group");
    GVariant *params;
    if (group) {
        GVariantBuilder events;
        g_variant_builder_init(&events, G_VARIANT_TYPE("a(isvu)"));
        g_variant_builder_add(&events, "(isvu)", 3, "clicked", g_variant_new_int32(0), 0);
        params = g_variant_new("(@a(isvu))", g_variant_builder_end(&events));
    } else {
        params = g_variant_new("(isvu)", 3, "clicked", g_variant_new_int32(0), 0);
    }
    GError *error = NULL;
    GVariant *reply = g_dbus_connection_call_sync(client, NULL, "/MenuBar", MENU,
        group ? "EventGroup" : "Event", params,
        G_VARIANT_TYPE(group ? "(ai)" : "()"), G_DBUS_CALL_FLAGS_NONE, 3000, NULL, &error);
    int status;
    if (!reply) {
        g_printerr("Quit reply lost: %s\n", error ? error->message : "unknown error");
        g_clear_error(&error);
        kill(child, SIGKILL);
        waitpid(child, &status, 0);
        g_object_unref(client);
        return 1;
    }
    g_variant_unref(reply);
    g_assert_cmpint(waitpid(child, &status, 0), ==, child);
    g_assert_true(WIFEXITED(status));
    g_assert_cmpint(WEXITSTATUS(status), ==, 0);
    g_object_unref(client);
    return 0;
}
