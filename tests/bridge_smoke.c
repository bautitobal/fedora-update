/* In-memory validation of the actual D-Bus data, without a running session bus.
 * Compile: cc tests/bridge_smoke.c $(pkg-config --cflags --libs gio-2.0) -o build/bridge-smoke
 */
#include "../internal/tray/bridge.c"

int main(void) {
    GError *error = NULL;
    GDBusNodeInfo *item = g_dbus_node_info_new_for_xml(item_xml, &error);
    g_assert_no_error(error); g_assert_nonnull(item);
    GDBusNodeInfo *menu = g_dbus_node_info_new_for_xml(menu_xml, &error);
    g_assert_no_error(error); g_assert_nonnull(menu);
    FuTray *t = g_new0(FuTray, 1);
    g_queue_init(&t->actions);
    t->state = g_strdup("3 actualizaciones disponibles");
    for (int i=0; i<3; i++) t->labels[i] = g_strdup("acción");
    unsigned char pixels[64*64*4] = {0};
    t->icon = g_bytes_new(pixels, sizeof(pixels));
    for (int i=0; item->interfaces[0]->properties[i]; i++) {
        GDBusPropertyInfo *info = item->interfaces[0]->properties[i];
        GVariant *value = g_variant_ref_sink(property(NULL,NULL,NULL,SNI,info->name,&error,t));
        g_assert_no_error(error);
        g_assert_true(g_variant_is_of_type(value,G_VARIANT_TYPE(info->signature)));
        g_assert_true(g_variant_is_normal_form(value));
        g_variant_unref(value);
    }
    for (int i=0; menu->interfaces[0]->properties[i]; i++) {
        GDBusPropertyInfo *info = menu->interfaces[0]->properties[i];
        GVariant *value = g_variant_ref_sink(property(NULL,NULL,NULL,MENU,info->name,&error,t));
        g_assert_true(g_variant_is_of_type(value,G_VARIANT_TYPE(info->signature)));
        g_variant_unref(value);
    }
    GVariant *title = g_variant_ref_sink(property(NULL,NULL,NULL,SNI,"Title",&error,t));
    g_assert_cmpstr(g_variant_get_string(title,NULL),==,"fedora-update");
    GVariant *tooltip = g_variant_ref_sink(property(NULL,NULL,NULL,SNI,"ToolTip",&error,t));
    GVariant *heading = g_variant_get_child_value(tooltip,2);
    GVariant *body = g_variant_get_child_value(tooltip,3);
    g_assert_cmpstr(g_variant_get_string(heading,NULL),==,"fedora-update");
    g_assert_cmpstr(g_variant_get_string(body,NULL),==,t->state);
    g_assert_cmpstr(g_variant_get_string(title,NULL),!=,g_variant_get_string(body,NULL));
    g_variant_unref(body); g_variant_unref(heading); g_variant_unref(tooltip); g_variant_unref(title);
    GVariant *tree = g_variant_ref_sink(layout(t,0,-1));
    g_assert_true(g_variant_is_of_type(tree,G_VARIANT_TYPE("(ia{sv}av)")));
    GVariant *children = g_variant_get_child_value(tree,2);
    g_assert_cmpuint(g_variant_n_children(children),==,3);
    g_variant_unref(children);
    GVariant *reply = g_variant_ref_sink(g_variant_new("(u@(ia{sv}av))",1,tree));
    g_assert_true(g_variant_is_of_type(reply,G_VARIANT_TYPE("(u(ia{sv}av))")));
    g_assert_true(g_variant_is_normal_form(reply));
    g_variant_unref(reply); g_variant_unref(tree);
    GVariant *event = g_variant_ref_sink(g_variant_new("(isvu)",2,"clicked",g_variant_new_int32(0),0));
    int id; const char *name; GVariant *value; guint stamp;
    g_variant_get(event,"(i&svu)",&id,&name,&value,&stamp);
    enqueue(t,id,name); g_variant_unref(value);g_variant_unref(event);
    g_assert_cmpint(GPOINTER_TO_INT(g_queue_pop_head(&t->actions)),==,2);
    g_assert_cmpint(GPOINTER_TO_INT(g_queue_pop_head(&t->actions)),==,0);
    g_dbus_node_info_unref(item);g_dbus_node_info_unref(menu);fu_tray_free(t);
    g_print("D-Bus introspection, properties, menu layouts and events: OK\n");
    return 0;
}
