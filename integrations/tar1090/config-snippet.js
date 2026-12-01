// ---------------------------------------------------------------------------
// tar1090: use the offline vector map served by maps-serve
//
// Paste this at the END of tar1090's config.js, e.g.
//     sudo nano /usr/local/share/tar1090/html/config.js
// (tar1090's installer keeps config.js across updates; it replaces layers.js,
// so do NOT patch layers.js.)
//
// Why this works (tar1090 source, checked on master):
//  - early.js creates the global `custom_layers` collection BEFORE config.js runs.
//  - layers.js puts `custom_layers` in a "Custom" layer group.
//  - script.js picks the default base map by `name` and calls its `onVisible`.
//  - The bundled OpenLayers (libs/ol-custom-*.js) already contains
//    ol.layer.VectorTile, ol.format.MVT and ol-mapbox-style (ol.mapboxStyle),
//    which tar1090 itself uses for its "OpenFreeMap Offl." layers.
// ---------------------------------------------------------------------------
(function () {
    // The address the BROWSER uses to reach maps-serve (not the address of the Pi).
    // maps-serve fills the tile and glyph URLs of the style from this same host.
    const MAPS_SERVE = "http://192.168.2.7:8080";
    const styleUrl = MAPS_SERVE + "/style/openmaptiles.json";

    custom_layers.push(new ol.layer.VectorTile({
        type: 'base',
        name: 'local_vector',
        title: 'Local offline map',
        declutter: true,
        // Applied lazily, the first time the layer is shown.
        onVisible: function (layer) {
            if (layer.get('styleApplied')) return;
            layer.set('styleApplied', true);
            ol.mapboxStyle.applyStyle(layer, styleUrl);
            ol.mapboxStyle.applyBackground(layer, styleUrl);
        },
    }));

    // Show it by default. A map already chosen in this browser (saved in
    // localStorage) wins over this, so pick "Local offline map" once in the layer menu.
    MapType_tar1090 = 'local_vector';
})();
