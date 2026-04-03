declare global {
    interface Window {
      naver: typeof naver;
    }
    namespace naver.maps {
      class Map {
        constructor(el: HTMLElement, opts: object);
        setCenter(latLng: LatLng): void;
        setZoom(zoom: number, effect?: boolean): void;
        fitBounds(bounds: LatLngBounds, margin?: { top: number; right: number; bottom: number; left: number }): void;
      }
      class LatLng {
        constructor(lat: number, lng: number);
        lat(): number;
        lng(): number;
      }
      class LatLngBounds {
        constructor(sw: LatLng, ne: LatLng);
        extend(latLng: LatLng): LatLngBounds;
      }
      class TM128Coord {
        constructor(x: number, y: number);
      }
      namespace TransCoord {
        function fromTM128ToLatLng(
          tm128: TM128Coord,
          callback: (latlng: LatLng) => void
        ): void;
      }
      class Polyline {
        constructor(opts: object);
        setMap(map: Map | null): void;
      }
      class Marker {
        constructor(opts: object);
        setPosition(latLng: LatLng): void;
        setMap(map: Map | null): void;
      }
      class Point {
        constructor(x: number, y: number);
      }
      namespace Event {
        function addListener(
          target: object,
          eventName: string,
          listener: (e: { coord: { lat(): number; lng(): number } }) => void
        ): unknown;
        function removeListener(listener: unknown): void;
      }
      namespace Service {
        const Status: { OK: number; ERROR: number };
        function reverseGeocode(
          options: { location: LatLng } | { coords: LatLng },
          callback: (status: number, response: unknown) => void
        ): void;
      }
    }
  }
  
  export {};