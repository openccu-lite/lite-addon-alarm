// The page's own pictures: line drawings on a 24 px grid, drawn in the colour of the text. As
// path data, so that the page's Icon draws them by name and the kit's navigation takes them as
// its icon data.
import type {IconData} from 'occulite-ui/icons';

export const PATHS: Record<string, string[]> = {
    // an open padlock: disarmed
    disarmed: ['M6 11h12v9.500H6z', 'M8.500 11V7.500a3.500 3.500 0 0 1 6.800-1.200', 'M12 14.800v2.200'],
    // a shield with a house in it: perimeter - at home
    perimeter: ['M12 2.800 19.500 5.600v6.100c0 4.400-3 8.100-7.500 9.500-4.500-1.400-7.500-5.100-7.500-9.500V5.600Z', 'M8.600 12.300 12 9.300l3.400 3v3.600H8.600z'],
    // a shield with a tick: full protection
    full: ['M12 2.800 19.500 5.600v6.100c0 4.400-3 8.100-7.500 9.500-4.500-1.400-7.500-5.100-7.500-9.500V5.600Z', 'M8.700 12.200l2.300 2.300 4.300-4.600'],
    // a bell that rings: alarm
    alarm: ['M12 4.200a5.300 5.300 0 0 0-5.300 5.300v3.700L5 16.300h14l-1.700-3.100V9.500A5.300 5.300 0 0 0 12 4.200Z', 'M10.200 19a1.900 1.900 0 0 0 3.600 0', 'M3.300 8.200a9.300 9.300 0 0 1 2.300-4.300', 'M20.700 8.200a9.300 9.300 0 0 0-2.300-4.300'],
    // a bell with a stroke through it: silence
    silence: ['M9.300 4.900A5.300 5.300 0 0 1 17.300 9.500v3.700l.9 1.600', 'M15.800 16.300H5l1.700-3.100V9.500c0-.600.100-1.200.300-1.700', 'M10.200 19a1.900 1.900 0 0 0 3.600 0', 'M4 4l16 16'],
    check: ['M5 12.500l4.500 4.500L19 7.500'],
    warning: ['M12 3.500 21.500 20h-19Z', 'M12 10v4.500', 'M12 17.300v.100'],
    battery: ['M3.500 8h15v8h-15z', 'M20.500 10.500v3', 'M6.500 10.500v3'],
    signal: ['M4 18.500v-2', 'M9 18.500v-5.500', 'M14 18.500v-9', 'M19 18.500V5', 'M3 4l18 17'],
    siren: ['M7 17v-5a5 5 0 0 1 10 0v5', 'M5 17h14v3H5z', 'M12 3.500v-1', 'M5.200 5.700l-.800-.800', 'M18.800 5.700l.800-.800'],
    sensor: ['M5 4h9v16H5z', 'M17 7v10', 'M10.500 12h-2'],
    log: ['M6 3.500h9l3.500 3.500v13.500H6z', 'M9 11h6.500', 'M9 14.500h6.500', 'M9 7.500h3'],
    edit: ['M4 20l1-4.500L16.500 4l3.500 3.500L8.500 19Z', 'M14.500 6l3.500 3.500'],
    trash: ['M5 7h14', 'M9.500 7V4.500h5V7', 'M7 7l1 13h8l1-13', 'M10.500 10.500v6', 'M13.500 10.500v6'],
    plus: ['M12 5v14', 'M5 12h14'],
    play: ['M8 5.500v13l10-6.500Z'],
    download: ['M12 4v11', 'M7.500 11l4.500 4.500 4.500-4.500', 'M5 19.500h14'],
    eye: ['M2.500 12s3.500-6.500 9.500-6.500 9.500 6.500 9.500 6.500-3.500 6.500-9.500 6.500S2.500 12 2.500 12Z', 'M12 9.500a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5Z'],
    file: ['M6 3.500h9l3.500 3.500v13.500H6z', 'M9.500 10l5 5', 'M14.500 10l-5 5'],
    state: ['M12 3.500a8.500 8.500 0 1 0 8.500 8.500', 'M12 7.500V12l3 2', 'M16.500 3.500h4v4'],
    // a remote with its keys: the control devices
    key: ['M7.500 3.500h9v17h-9z', 'M10.500 7.500h3', 'M10.500 11.500h3', 'M10.500 15.500h3'],
    // a house: the areas
    area: ['M4 11.500 12 4.500l8 7', 'M6.500 10v9.500h11V10', 'M10.500 19.500v-5h3v5'],
    // two arrows round: a new token
    refresh: ['M19.500 12a7.500 7.500 0 0 1-13.300 4.800', 'M4.500 12a7.500 7.500 0 0 1 13.300-4.800', 'M18 3.500v3.800h-3.800', 'M6 20.500v-3.800h3.800'],
    // a question mark: the guide
    help: ['M9.200 9.300a2.900 2.900 0 1 1 4.300 2.500c-.900.500-1.500 1.100-1.500 2.200', 'M12 17.300v.100'],
};

/** A picture as the kit's icon data: for the navigation's entries. */
export function iconData(name: string): IconData {
    return {paths: PATHS[name] ?? [], mode: 'stroke', strokeWidth: 1.8};
}
