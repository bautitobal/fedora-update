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
    t->item_info = g_dbus_node_info_new_for_xml(item_xml, &error);
    g_assert_no_error(error);
    t->item_id = g_dbus_connection_register_object(t->bus, "/StatusNotifierItem", t->item_info->interfaces[0], &vtable, t, NULL, &error);
    g_assert_no_error(error);
    g_assert_cmpuint(t->item_id, !=, 0);
    t->menu_info = g_dbus_node_info_new_for_xml(menu_xml, &error);
    g_assert_no_error(error);
    t->menu_id = g_dbus_connection_register_object(t->bus, "/MenuBar", t->menu_info->interfaces[0], &vtable, t, NULL, &error);
    g_assert_no_error(error);
    g_assert_cmpuint(t->menu_id, !=, 0);
    unsigned char pixels[64*64*4];
    memset(pixels, 0x11, sizeof(pixels));
    fu_tray_update(t, "pending", pixels, sizeof(pixels));
    g_dbus_connection_start_message_processing(t->bus);
    for (int i = 0; i < 3000; i++) {
        int action = fu_tray_poll(t);
        if (action == 2) {
            memset(pixels, 0x22, sizeof(pixels));
            fu_tray_update(t, "ready", pixels, sizeof(pixels));
        } else if (action == 3) {
            fu_tray_free(t);
            // Mirror main's os.Exit: queued I/O gets no extra grace period.
            _exit(0);
        }
        g_usleep(1000);
    }
    _exit(2);
}

static void verify_state(GVariant *properties, const char *expected, unsigned char pixel) {
    GVariant *title = g_variant_lookup_value(properties, "Title", G_VARIANT_TYPE_STRING);
    g_assert_nonnull(title);
    g_assert_cmpstr(g_variant_get_string(title,NULL),==,"fedora-update");
    GVariant *tooltip = g_variant_lookup_value(properties, "ToolTip", G_VARIANT_TYPE("(sa(iiay)ss)"));
    g_assert_nonnull(tooltip);
    GVariant *heading = g_variant_get_child_value(tooltip,2);
    GVariant *body = g_variant_get_child_value(tooltip,3);
    g_assert_cmpstr(g_variant_get_string(heading,NULL),==,"fedora-update");
    g_assert_cmpstr(g_variant_get_string(body,NULL),==,expected);
    GVariant *icons = g_variant_lookup_value(properties, "IconPixmap", G_VARIANT_TYPE("a(iiay)"));
    g_assert_nonnull(icons);
    GVariant *icon = g_variant_get_child_value(icons,0);
    GVariant *bytes = g_variant_get_child_value(icon,2);
    gsize count;
    const unsigned char *data = g_variant_get_fixed_array(bytes,&count,1);
    g_assert_cmpuint(count,==,64*64*4);
    g_assert_cmpuint(data[0],==,pixel);
    g_variant_unref(bytes); g_variant_unref(icon); g_variant_unref(icons);
    g_variant_unref(body); g_variant_unref(heading); g_variant_unref(tooltip); g_variant_unref(title);
}
static void state_changed(GDBusConnection *connection, const char *sender, const char *path,
                          const char *interface, const char *signal, GVariant *params, gpointer data) {
    const char *changed_interface;
    GVariant *properties, *invalidated;
    g_variant_get(params,"(&s@a{sv}@as)",&changed_interface,&properties,&invalidated);
    if (!strcmp(changed_interface,SNI)) {
        // The initial signal may still be queued when we subscribe.
        GVariant *tooltip = g_variant_lookup_value(properties,"ToolTip",NULL);
        if (tooltip) {
            GVariant *body = g_variant_get_child_value(tooltip,3);
            if (!strcmp(g_variant_get_string(body,NULL),"ready")) {
                verify_state(properties,"ready",0x22);
                *(gboolean *)data = TRUE;
            }
            g_variant_unref(body); g_variant_unref(tooltip);
        }
    }
    g_variant_unref(properties); g_variant_unref(invalidated);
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
    GError *error = NULL;
    GVariant *properties_reply = g_dbus_connection_call_sync(client,NULL,"/StatusNotifierItem",
        "org.freedesktop.DBus.Properties","GetAll",g_variant_new("(s)",SNI),
        G_VARIANT_TYPE("(a{sv})"),G_DBUS_CALL_FLAGS_NONE,3000,NULL,&error);
    g_assert_no_error(error); g_assert_nonnull(properties_reply);
    GVariant *properties = g_variant_get_child_value(properties_reply,0);
    verify_state(properties,"pending",0x11);
    g_variant_unref(properties); g_variant_unref(properties_reply);
    gboolean updated = FALSE;
    guint subscription = g_dbus_connection_signal_subscribe(client,NULL,
        "org.freedesktop.DBus.Properties","PropertiesChanged","/StatusNotifierItem",NULL,
        G_DBUS_SIGNAL_FLAGS_NONE,state_changed,&updated,NULL);
    GVariant *checked = g_dbus_connection_call_sync(client,NULL,"/MenuBar",MENU,"Event",
        g_variant_new("(isvu)",2,"clicked",g_variant_new_int32(0),0),
        G_VARIANT_TYPE("()"),G_DBUS_CALL_FLAGS_NONE,3000,NULL,&error);
    g_assert_no_error(error); g_assert_nonnull(checked); g_variant_unref(checked);
    for (int i=0; i<2000 && !updated; i++) {
        while (g_main_context_pending(NULL)) g_main_context_iteration(NULL,FALSE);
        if (!updated) g_usleep(1000);
    }
    g_assert_true(updated);
    g_dbus_connection_signal_unsubscribe(client,subscription);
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
