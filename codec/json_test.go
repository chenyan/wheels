package codec

import (
	"fmt"
	"testing"
)

func TestJSON2Markdown(t *testing.T) {
	json := `{
  "current_condition": [
    {
      "FeelsLikeC": "28",
      "FeelsLikeF": "82",
      "cloudcover": "75",
      "humidity": "83",
      "lang_zh": [
        {
          "value": "局部多云"
        }
      ],
      "localObsDateTime": "2026-04-04 04:57 AM",
      "observation_time": "08:57 PM",
      "precipInches": "0.0",
      "precipMM": "0.0",
      "pressure": "1006",
      "pressureInches": "30",
      "temp_C": "25",
      "temp_F": "77",
      "uvIndex": "0",
      "visibility": "10",
      "visibilityMiles": "6",
      "weatherCode": "116",
      "weatherDesc": [
        {
          "value": "Partly cloudy"
        }
      ],
      "weatherIconUrl": [
        {
          "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0004_black_low_cloud.png"
        }
      ],
      "winddir16Point": "NE",
      "winddirDegree": "54",
      "windspeedKmph": "5",
      "windspeedMiles": "3"
    }
  ],
  "nearest_area": [
    {
      "areaName": [
        {
          "value": "Samah"
        }
      ],
      "country": [
        {
          "value": "China"
        }
      ],
      "latitude": "18.243",
      "longitude": "109.505",
      "population": "0",
      "region": [
        {
          "value": "Hainan"
        }
      ],
      "weatherUrl": [
        {
          "value": "https://www.worldweatheronline.com/v2/weather.aspx?q=18.243,109.505"
        }
      ]
    }
  ],
  "request": [
    {
      "query": "Lat 18.25 and Lon 109.50",
      "type": "LatLon"
    }
  ],
  "weather": [
    {
      "astronomy": [
        {
          "moon_illumination": "96",
          "moon_phase": "Waning Gibbous",
          "moonrise": "08:53 PM",
          "moonset": "07:36 AM",
          "sunrise": "06:34 AM",
          "sunset": "06:56 PM"
        }
      ],
      "avgtempC": "26",
      "avgtempF": "78",
      "date": "2026-04-04",
      "hourly": [
        {
          "DewPointC": "22",
          "DewPointF": "71",
          "FeelsLikeC": "25",
          "FeelsLikeF": "78",
          "HeatIndexC": "25",
          "HeatIndexF": "78",
          "WindChillC": "23",
          "WindChillF": "74",
          "WindGustKmph": "10",
          "WindGustMiles": "6",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "10",
          "chanceofovercast": "0",
          "chanceofrain": "0",
          "chanceofremdry": "81",
          "chanceofsnow": "0",
          "chanceofsunshine": "94",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "16",
          "diffRad": "0.0",
          "humidity": "91",
          "lang_zh": [
            {
              "value": "晴朗"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1009",
          "pressureInches": "30",
          "shortRad": "0.0",
          "tempC": "23",
          "tempF": "74",
          "time": "0",
          "uvIndex": "0",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "113",
          "weatherDesc": [
            {
              "value": "Clear "
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0008_clear_sky_night.png"
            }
          ],
          "winddir16Point": "E",
          "winddirDegree": "100",
          "windspeedKmph": "5",
          "windspeedMiles": "3"
        },
        {
          "DewPointC": "21",
          "DewPointF": "70",
          "FeelsLikeC": "25",
          "FeelsLikeF": "77",
          "HeatIndexC": "25",
          "HeatIndexF": "77",
          "WindChillC": "23",
          "WindChillF": "73",
          "WindGustKmph": "9",
          "WindGustMiles": "6",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "0",
          "chanceofovercast": "31",
          "chanceofrain": "0",
          "chanceofremdry": "82",
          "chanceofsnow": "0",
          "chanceofsunshine": "81",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "39",
          "diffRad": "0.0",
          "humidity": "92",
          "lang_zh": [
            {
              "value": "局部多云"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1007",
          "pressureInches": "30",
          "shortRad": "0.0",
          "tempC": "23",
          "tempF": "73",
          "time": "300",
          "uvIndex": "0",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "116",
          "weatherDesc": [
            {
              "value": "Partly Cloudy "
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0004_black_low_cloud.png"
            }
          ],
          "winddir16Point": "NE",
          "winddirDegree": "43",
          "windspeedKmph": "5",
          "windspeedMiles": "3"
        },
        {
          "DewPointC": "21",
          "DewPointF": "70",
          "FeelsLikeC": "25",
          "FeelsLikeF": "77",
          "HeatIndexC": "25",
          "HeatIndexF": "77",
          "WindChillC": "23",
          "WindChillF": "73",
          "WindGustKmph": "9",
          "WindGustMiles": "6",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "0",
          "chanceofovercast": "33",
          "chanceofrain": "0",
          "chanceofremdry": "91",
          "chanceofsnow": "0",
          "chanceofsunshine": "87",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "32",
          "diffRad": "0.0",
          "humidity": "92",
          "lang_zh": [
            {
              "value": "局部多云"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1007",
          "pressureInches": "30",
          "shortRad": "0.0",
          "tempC": "23",
          "tempF": "73",
          "time": "600",
          "uvIndex": "0",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "116",
          "weatherDesc": [
            {
              "value": "Partly Cloudy "
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0004_black_low_cloud.png"
            }
          ],
          "winddir16Point": "ENE",
          "winddirDegree": "77",
          "windspeedKmph": "5",
          "windspeedMiles": "3"
        },
        {
          "DewPointC": "22",
          "DewPointF": "72",
          "FeelsLikeC": "30",
          "FeelsLikeF": "86",
          "HeatIndexC": "30",
          "HeatIndexF": "86",
          "WindChillC": "27",
          "WindChillF": "81",
          "WindGustKmph": "11",
          "WindGustMiles": "7",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "96",
          "chanceofovercast": "0",
          "chanceofrain": "0",
          "chanceofremdry": "85",
          "chanceofsnow": "0",
          "chanceofsunshine": "86",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "6",
          "diffRad": "70.1",
          "humidity": "74",
          "lang_zh": [
            {
              "value": "晴天"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1009",
          "pressureInches": "30",
          "shortRad": "408.1",
          "tempC": "27",
          "tempF": "81",
          "time": "900",
          "uvIndex": "2",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "113",
          "weatherDesc": [
            {
              "value": "Sunny"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0001_sunny.png"
            }
          ],
          "winddir16Point": "SE",
          "winddirDegree": "129",
          "windspeedKmph": "9",
          "windspeedMiles": "6"
        },
        {
          "DewPointC": "22",
          "DewPointF": "72",
          "FeelsLikeC": "33",
          "FeelsLikeF": "91",
          "HeatIndexC": "33",
          "HeatIndexF": "91",
          "WindChillC": "29",
          "WindChillF": "85",
          "WindGustKmph": "16",
          "WindGustMiles": "10",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "97",
          "chanceofovercast": "0",
          "chanceofrain": "0",
          "chanceofremdry": "85",
          "chanceofsnow": "0",
          "chanceofsunshine": "85",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "9",
          "diffRad": "82.0",
          "humidity": "66",
          "lang_zh": [
            {
              "value": "晴天"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1008",
          "pressureInches": "30",
          "shortRad": "706.9",
          "tempC": "29",
          "tempF": "85",
          "time": "1200",
          "uvIndex": "9",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "113",
          "weatherDesc": [
            {
              "value": "Sunny"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0001_sunny.png"
            }
          ],
          "winddir16Point": "SSE",
          "winddirDegree": "164",
          "windspeedKmph": "14",
          "windspeedMiles": "9"
        },
        {
          "DewPointC": "23",
          "DewPointF": "73",
          "FeelsLikeC": "33",
          "FeelsLikeF": "92",
          "HeatIndexC": "33",
          "HeatIndexF": "92",
          "WindChillC": "29",
          "WindChillF": "85",
          "WindGustKmph": "16",
          "WindGustMiles": "10",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "96",
          "chanceofovercast": "0",
          "chanceofrain": "0",
          "chanceofremdry": "85",
          "chanceofsnow": "0",
          "chanceofsunshine": "91",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "7",
          "diffRad": "93.2",
          "humidity": "67",
          "lang_zh": [
            {
              "value": "晴天"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1005",
          "pressureInches": "30",
          "shortRad": "895.1",
          "tempC": "29",
          "tempF": "85",
          "time": "1500",
          "uvIndex": "5",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "113",
          "weatherDesc": [
            {
              "value": "Sunny"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0001_sunny.png"
            }
          ],
          "winddir16Point": "S",
          "winddirDegree": "177",
          "windspeedKmph": "14",
          "windspeedMiles": "9"
        },
        {
          "DewPointC": "23",
          "DewPointF": "74",
          "FeelsLikeC": "31",
          "FeelsLikeF": "87",
          "HeatIndexC": "31",
          "HeatIndexF": "87",
          "WindChillC": "27",
          "WindChillF": "81",
          "WindGustKmph": "14",
          "WindGustMiles": "8",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "92",
          "chanceofovercast": "0",
          "chanceofrain": "0",
          "chanceofremdry": "90",
          "chanceofsnow": "0",
          "chanceofsunshine": "92",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "6",
          "diffRad": "81.7",
          "humidity": "78",
          "lang_zh": [
            {
              "value": "晴天"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1005",
          "pressureInches": "30",
          "shortRad": "608.8",
          "tempC": "27",
          "tempF": "81",
          "time": "1800",
          "uvIndex": "0",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "113",
          "weatherDesc": [
            {
              "value": "Sunny"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0001_sunny.png"
            }
          ],
          "winddir16Point": "SSE",
          "winddirDegree": "166",
          "windspeedKmph": "11",
          "windspeedMiles": "7"
        },
        {
          "DewPointC": "23",
          "DewPointF": "74",
          "FeelsLikeC": "27",
          "FeelsLikeF": "80",
          "HeatIndexC": "27",
          "HeatIndexF": "80",
          "WindChillC": "24",
          "WindChillF": "75",
          "WindGustKmph": "20",
          "WindGustMiles": "13",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "15",
          "chanceofovercast": "0",
          "chanceofrain": "0",
          "chanceofremdry": "82",
          "chanceofsnow": "0",
          "chanceofsunshine": "89",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "14",
          "diffRad": "0.0",
          "humidity": "94",
          "lang_zh": [
            {
              "value": "晴朗"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1006",
          "pressureInches": "30",
          "shortRad": "0.0",
          "tempC": "24",
          "tempF": "75",
          "time": "2100",
          "uvIndex": "0",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "113",
          "weatherDesc": [
            {
              "value": "Clear "
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0008_clear_sky_night.png"
            }
          ],
          "winddir16Point": "ENE",
          "winddirDegree": "77",
          "windspeedKmph": "11",
          "windspeedMiles": "7"
        }
      ],
      "maxtempC": "30",
      "maxtempF": "85",
      "mintempC": "23",
      "mintempF": "73",
      "sunHour": "12.0",
      "totalSnow_cm": "0.0",
      "uvIndex": "2"
    },
    {
      "astronomy": [
        {
          "moon_illumination": "92",
          "moon_phase": "Waning Gibbous",
          "moonrise": "09:47 PM",
          "moonset": "08:15 AM",
          "sunrise": "06:33 AM",
          "sunset": "06:56 PM"
        }
      ],
      "avgtempC": "26",
      "avgtempF": "79",
      "date": "2026-04-05",
      "hourly": [
        {
          "DewPointC": "24",
          "DewPointF": "74",
          "FeelsLikeC": "27",
          "FeelsLikeF": "81",
          "HeatIndexC": "27",
          "HeatIndexF": "81",
          "WindChillC": "24",
          "WindChillF": "76",
          "WindGustKmph": "15",
          "WindGustMiles": "9",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "16",
          "chanceofovercast": "81",
          "chanceofrain": "88",
          "chanceofremdry": "0",
          "chanceofsnow": "0",
          "chanceofsunshine": "0",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "60",
          "diffRad": "0.0",
          "humidity": "95",
          "lang_zh": [
            {
              "value": "薄雾"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1007",
          "pressureInches": "30",
          "shortRad": "0.0",
          "tempC": "24",
          "tempF": "76",
          "time": "0",
          "uvIndex": "0",
          "visibility": "2",
          "visibilityMiles": "1",
          "weatherCode": "143",
          "weatherDesc": [
            {
              "value": "Mist"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0006_mist.png"
            }
          ],
          "winddir16Point": "E",
          "winddirDegree": "98",
          "windspeedKmph": "9",
          "windspeedMiles": "6"
        },
        {
          "DewPointC": "23",
          "DewPointF": "74",
          "FeelsLikeC": "27",
          "FeelsLikeF": "80",
          "HeatIndexC": "27",
          "HeatIndexF": "80",
          "WindChillC": "24",
          "WindChillF": "75",
          "WindGustKmph": "9",
          "WindGustMiles": "6",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "15",
          "chanceofovercast": "80",
          "chanceofrain": "72",
          "chanceofremdry": "0",
          "chanceofsnow": "0",
          "chanceofsunshine": "0",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "72",
          "diffRad": "0.0",
          "humidity": "95",
          "lang_zh": [
            {
              "value": "薄雾"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1006",
          "pressureInches": "30",
          "shortRad": "0.0",
          "tempC": "24",
          "tempF": "75",
          "time": "300",
          "uvIndex": "0",
          "visibility": "2",
          "visibilityMiles": "1",
          "weatherCode": "143",
          "weatherDesc": [
            {
              "value": "Mist"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0006_mist.png"
            }
          ],
          "winddir16Point": "ENE",
          "winddirDegree": "70",
          "windspeedKmph": "5",
          "windspeedMiles": "3"
        },
        {
          "DewPointC": "23",
          "DewPointF": "73",
          "FeelsLikeC": "26",
          "FeelsLikeF": "79",
          "HeatIndexC": "26",
          "HeatIndexF": "79",
          "WindChillC": "24",
          "WindChillF": "75",
          "WindGustKmph": "13",
          "WindGustMiles": "8",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "10",
          "chanceofovercast": "87",
          "chanceofrain": "0",
          "chanceofremdry": "86",
          "chanceofsnow": "0",
          "chanceofsunshine": "6",
          "chanceofthunder": "2",
          "chanceofwindy": "0",
          "cloudcover": "55",
          "diffRad": "0.0",
          "humidity": "95",
          "lang_zh": [
            {
              "value": "薄雾"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1006",
          "pressureInches": "30",
          "shortRad": "0.0",
          "tempC": "24",
          "tempF": "75",
          "time": "600",
          "uvIndex": "0",
          "visibility": "2",
          "visibilityMiles": "1",
          "weatherCode": "143",
          "weatherDesc": [
            {
              "value": "Mist"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0006_mist.png"
            }
          ],
          "winddir16Point": "ENE",
          "winddirDegree": "74",
          "windspeedKmph": "8",
          "windspeedMiles": "5"
        },
        {
          "DewPointC": "23",
          "DewPointF": "73",
          "FeelsLikeC": "31",
          "FeelsLikeF": "88",
          "HeatIndexC": "31",
          "HeatIndexF": "88",
          "WindChillC": "28",
          "WindChillF": "82",
          "WindGustKmph": "13",
          "WindGustMiles": "8",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "89",
          "chanceofovercast": "0",
          "chanceofrain": "0",
          "chanceofremdry": "84",
          "chanceofsnow": "0",
          "chanceofsunshine": "87",
          "chanceofthunder": "4",
          "chanceofwindy": "0",
          "cloudcover": "16",
          "diffRad": "70.0",
          "humidity": "74",
          "lang_zh": [
            {
              "value": "晴天"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1008",
          "pressureInches": "30",
          "shortRad": "408.7",
          "tempC": "28",
          "tempF": "82",
          "time": "900",
          "uvIndex": "2",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "113",
          "weatherDesc": [
            {
              "value": "Sunny"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0001_sunny.png"
            }
          ],
          "winddir16Point": "SE",
          "winddirDegree": "126",
          "windspeedKmph": "11",
          "windspeedMiles": "7"
        },
        {
          "DewPointC": "23",
          "DewPointF": "73",
          "FeelsLikeC": "33",
          "FeelsLikeF": "91",
          "HeatIndexC": "33",
          "HeatIndexF": "91",
          "WindChillC": "29",
          "WindChillF": "85",
          "WindGustKmph": "18",
          "WindGustMiles": "11",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "93",
          "chanceofovercast": "0",
          "chanceofrain": "0",
          "chanceofremdry": "88",
          "chanceofsnow": "0",
          "chanceofsunshine": "90",
          "chanceofthunder": "26",
          "chanceofwindy": "0",
          "cloudcover": "15",
          "diffRad": "80.2",
          "humidity": "67",
          "lang_zh": [
            {
              "value": "晴天"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1008",
          "pressureInches": "30",
          "shortRad": "708.0",
          "tempC": "29",
          "tempF": "85",
          "time": "1200",
          "uvIndex": "8",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "113",
          "weatherDesc": [
            {
              "value": "Sunny"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0001_sunny.png"
            }
          ],
          "winddir16Point": "SSE",
          "winddirDegree": "163",
          "windspeedKmph": "15",
          "windspeedMiles": "10"
        },
        {
          "DewPointC": "23",
          "DewPointF": "73",
          "FeelsLikeC": "33",
          "FeelsLikeF": "91",
          "HeatIndexC": "33",
          "HeatIndexF": "91",
          "WindChillC": "29",
          "WindChillF": "85",
          "WindGustKmph": "19",
          "WindGustMiles": "12",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "92",
          "chanceofovercast": "0",
          "chanceofrain": "0",
          "chanceofremdry": "86",
          "chanceofsnow": "0",
          "chanceofsunshine": "91",
          "chanceofthunder": "15",
          "chanceofwindy": "0",
          "cloudcover": "6",
          "diffRad": "87.6",
          "humidity": "67",
          "lang_zh": [
            {
              "value": "晴天"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1006",
          "pressureInches": "30",
          "shortRad": "899.2",
          "tempC": "29",
          "tempF": "85",
          "time": "1500",
          "uvIndex": "5",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "113",
          "weatherDesc": [
            {
              "value": "Sunny"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0001_sunny.png"
            }
          ],
          "winddir16Point": "SSE",
          "winddirDegree": "152",
          "windspeedKmph": "17",
          "windspeedMiles": "10"
        },
        {
          "DewPointC": "23",
          "DewPointF": "74",
          "FeelsLikeC": "31",
          "FeelsLikeF": "88",
          "HeatIndexC": "31",
          "HeatIndexF": "88",
          "WindChillC": "27",
          "WindChillF": "81",
          "WindGustKmph": "17",
          "WindGustMiles": "11",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "87",
          "chanceofovercast": "0",
          "chanceofrain": "0",
          "chanceofremdry": "83",
          "chanceofsnow": "0",
          "chanceofsunshine": "90",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "16",
          "diffRad": "76.8",
          "humidity": "77",
          "lang_zh": [
            {
              "value": "晴天"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1005",
          "pressureInches": "30",
          "shortRad": "610.6",
          "tempC": "27",
          "tempF": "81",
          "time": "1800",
          "uvIndex": "0",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "113",
          "weatherDesc": [
            {
              "value": "Sunny"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0001_sunny.png"
            }
          ],
          "winddir16Point": "ESE",
          "winddirDegree": "119",
          "windspeedKmph": "14",
          "windspeedMiles": "9"
        },
        {
          "DewPointC": "24",
          "DewPointF": "75",
          "FeelsLikeC": "28",
          "FeelsLikeF": "82",
          "HeatIndexC": "28",
          "HeatIndexF": "82",
          "WindChillC": "25",
          "WindChillF": "77",
          "WindGustKmph": "20",
          "WindGustMiles": "12",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "15",
          "chanceofovercast": "30",
          "chanceofrain": "0",
          "chanceofremdry": "90",
          "chanceofsnow": "0",
          "chanceofsunshine": "79",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "34",
          "diffRad": "0.0",
          "humidity": "94",
          "lang_zh": [
            {
              "value": "局部多云"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1007",
          "pressureInches": "30",
          "shortRad": "0.0",
          "tempC": "25",
          "tempF": "77",
          "time": "2100",
          "uvIndex": "0",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "116",
          "weatherDesc": [
            {
              "value": "Partly Cloudy "
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0004_black_low_cloud.png"
            }
          ],
          "winddir16Point": "E",
          "winddirDegree": "82",
          "windspeedKmph": "12",
          "windspeedMiles": "8"
        }
      ],
      "maxtempC": "29",
      "maxtempF": "85",
      "mintempC": "24",
      "mintempF": "75",
      "sunHour": "12.0",
      "totalSnow_cm": "0.0",
      "uvIndex": "2"
    },
    {
      "astronomy": [
        {
          "moon_illumination": "86",
          "moon_phase": "Waning Gibbous",
          "moonrise": "10:40 PM",
          "moonset": "08:58 AM",
          "sunrise": "06:32 AM",
          "sunset": "06:57 PM"
        }
      ],
      "avgtempC": "27",
      "avgtempF": "80",
      "date": "2026-04-06",
      "hourly": [
        {
          "DewPointC": "24",
          "DewPointF": "75",
          "FeelsLikeC": "28",
          "FeelsLikeF": "82",
          "HeatIndexC": "28",
          "HeatIndexF": "82",
          "WindChillC": "25",
          "WindChillF": "77",
          "WindGustKmph": "15",
          "WindGustMiles": "10",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "17",
          "chanceofovercast": "90",
          "chanceofrain": "62",
          "chanceofremdry": "0",
          "chanceofsnow": "0",
          "chanceofsunshine": "0",
          "chanceofthunder": "47",
          "chanceofwindy": "0",
          "cloudcover": "84",
          "diffRad": "0.0",
          "humidity": "95",
          "lang_zh": [
            {
              "value": "薄雾"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1008",
          "pressureInches": "30",
          "shortRad": "0.0",
          "tempC": "25",
          "tempF": "77",
          "time": "0",
          "uvIndex": "0",
          "visibility": "2",
          "visibilityMiles": "1",
          "weatherCode": "143",
          "weatherDesc": [
            {
              "value": "Mist"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0006_mist.png"
            }
          ],
          "winddir16Point": "E",
          "winddirDegree": "101",
          "windspeedKmph": "9",
          "windspeedMiles": "6"
        },
        {
          "DewPointC": "24",
          "DewPointF": "75",
          "FeelsLikeC": "29",
          "FeelsLikeF": "84",
          "HeatIndexC": "29",
          "HeatIndexF": "84",
          "WindChillC": "25",
          "WindChillF": "78",
          "WindGustKmph": "13",
          "WindGustMiles": "8",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "81",
          "chanceofovercast": "86",
          "chanceofrain": "68",
          "chanceofremdry": "0",
          "chanceofsnow": "0",
          "chanceofsunshine": "0",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "85",
          "diffRad": "0.0",
          "humidity": "92",
          "lang_zh": [
            {
              "value": "周边有零星小雨"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1006",
          "pressureInches": "30",
          "shortRad": "0.0",
          "tempC": "25",
          "tempF": "78",
          "time": "300",
          "uvIndex": "0",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "176",
          "weatherDesc": [
            {
              "value": "Patchy rain nearby"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0025_light_rain_showers_night.png"
            }
          ],
          "winddir16Point": "ESE",
          "winddirDegree": "121",
          "windspeedKmph": "9",
          "windspeedMiles": "5"
        },
        {
          "DewPointC": "23",
          "DewPointF": "74",
          "FeelsLikeC": "29",
          "FeelsLikeF": "84",
          "HeatIndexC": "29",
          "HeatIndexF": "84",
          "WindChillC": "26",
          "WindChillF": "79",
          "WindGustKmph": "20",
          "WindGustMiles": "12",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "54",
          "chanceofovercast": "83",
          "chanceofrain": "0",
          "chanceofremdry": "88",
          "chanceofsnow": "0",
          "chanceofsunshine": "19",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "66",
          "diffRad": "0.0",
          "humidity": "84",
          "lang_zh": [
            {
              "value": "多云"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1007",
          "pressureInches": "30",
          "shortRad": "0.0",
          "tempC": "26",
          "tempF": "79",
          "time": "600",
          "uvIndex": "0",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "119",
          "weatherDesc": [
            {
              "value": "Cloudy "
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0004_black_low_cloud.png"
            }
          ],
          "winddir16Point": "ESE",
          "winddirDegree": "123",
          "windspeedKmph": "13",
          "windspeedMiles": "8"
        },
        {
          "DewPointC": "23",
          "DewPointF": "73",
          "FeelsLikeC": "32",
          "FeelsLikeF": "89",
          "HeatIndexC": "32",
          "HeatIndexF": "89",
          "WindChillC": "28",
          "WindChillF": "83",
          "WindGustKmph": "19",
          "WindGustMiles": "12",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "87",
          "chanceofovercast": "42",
          "chanceofrain": "0",
          "chanceofremdry": "91",
          "chanceofsnow": "0",
          "chanceofsunshine": "78",
          "chanceofthunder": "14",
          "chanceofwindy": "0",
          "cloudcover": "38",
          "diffRad": "132.5",
          "humidity": "74",
          "lang_zh": [
            {
              "value": "局部多云"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1009",
          "pressureInches": "30",
          "shortRad": "284.5",
          "tempC": "28",
          "tempF": "83",
          "time": "900",
          "uvIndex": "2",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "116",
          "weatherDesc": [
            {
              "value": "Partly Cloudy "
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0002_sunny_intervals.png"
            }
          ],
          "winddir16Point": "SE",
          "winddirDegree": "140",
          "windspeedKmph": "17",
          "windspeedMiles": "10"
        },
        {
          "DewPointC": "24",
          "DewPointF": "74",
          "FeelsLikeC": "34",
          "FeelsLikeF": "92",
          "HeatIndexC": "34",
          "HeatIndexF": "92",
          "WindChillC": "29",
          "WindChillF": "85",
          "WindGustKmph": "18",
          "WindGustMiles": "11",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "88",
          "chanceofovercast": "85",
          "chanceofrain": "70",
          "chanceofremdry": "0",
          "chanceofsnow": "0",
          "chanceofsunshine": "0",
          "chanceofthunder": "73",
          "chanceofwindy": "0",
          "cloudcover": "70",
          "diffRad": "148.6",
          "humidity": "71",
          "lang_zh": [
            {
              "value": "周边有零星小雨"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1010",
          "pressureInches": "30",
          "shortRad": "636.9",
          "tempC": "29",
          "tempF": "85",
          "time": "1200",
          "uvIndex": "9",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "176",
          "weatherDesc": [
            {
              "value": "Patchy rain nearby"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0009_light_rain_showers.png"
            }
          ],
          "winddir16Point": "SSE",
          "winddirDegree": "158",
          "windspeedKmph": "16",
          "windspeedMiles": "10"
        },
        {
          "DewPointC": "24",
          "DewPointF": "75",
          "FeelsLikeC": "34",
          "FeelsLikeF": "93",
          "HeatIndexC": "34",
          "HeatIndexF": "93",
          "WindChillC": "29",
          "WindChillF": "85",
          "WindGustKmph": "17",
          "WindGustMiles": "11",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "88",
          "chanceofovercast": "90",
          "chanceofrain": "62",
          "chanceofremdry": "0",
          "chanceofsnow": "0",
          "chanceofsunshine": "0",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "76",
          "diffRad": "94.7",
          "humidity": "72",
          "lang_zh": [
            {
              "value": "周边有零星小雨"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1007",
          "pressureInches": "30",
          "shortRad": "888.5",
          "tempC": "29",
          "tempF": "85",
          "time": "1500",
          "uvIndex": "6",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "176",
          "weatherDesc": [
            {
              "value": "Patchy rain nearby"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0009_light_rain_showers.png"
            }
          ],
          "winddir16Point": "SSE",
          "winddirDegree": "154",
          "windspeedKmph": "15",
          "windspeedMiles": "9"
        },
        {
          "DewPointC": "24",
          "DewPointF": "75",
          "FeelsLikeC": "32",
          "FeelsLikeF": "89",
          "HeatIndexC": "32",
          "HeatIndexF": "89",
          "WindChillC": "28",
          "WindChillF": "82",
          "WindGustKmph": "16",
          "WindGustMiles": "10",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "83",
          "chanceofovercast": "37",
          "chanceofrain": "0",
          "chanceofremdry": "83",
          "chanceofsnow": "0",
          "chanceofsunshine": "80",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "32",
          "diffRad": "84.4",
          "humidity": "81",
          "lang_zh": [
            {
              "value": "局部多云"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1007",
          "pressureInches": "30",
          "shortRad": "602.6",
          "tempC": "28",
          "tempF": "82",
          "time": "1800",
          "uvIndex": "0",
          "visibility": "10",
          "visibilityMiles": "6",
          "weatherCode": "116",
          "weatherDesc": [
            {
              "value": "Partly Cloudy "
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0002_sunny_intervals.png"
            }
          ],
          "winddir16Point": "SE",
          "winddirDegree": "128",
          "windspeedKmph": "13",
          "windspeedMiles": "8"
        },
        {
          "DewPointC": "24",
          "DewPointF": "75",
          "FeelsLikeC": "28",
          "FeelsLikeF": "83",
          "HeatIndexC": "28",
          "HeatIndexF": "83",
          "WindChillC": "25",
          "WindChillF": "77",
          "WindGustKmph": "18",
          "WindGustMiles": "11",
          "chanceoffog": "0",
          "chanceoffrost": "0",
          "chanceofhightemp": "54",
          "chanceofovercast": "93",
          "chanceofrain": "0",
          "chanceofremdry": "84",
          "chanceofsnow": "0",
          "chanceofsunshine": "11",
          "chanceofthunder": "0",
          "chanceofwindy": "0",
          "cloudcover": "39",
          "diffRad": "0.0",
          "humidity": "95",
          "lang_zh": [
            {
              "value": "薄雾"
            }
          ],
          "precipInches": "0.0",
          "precipMM": "0.0",
          "pressure": "1008",
          "pressureInches": "30",
          "shortRad": "0.0",
          "tempC": "25",
          "tempF": "77",
          "time": "2100",
          "uvIndex": "0",
          "visibility": "2",
          "visibilityMiles": "1",
          "weatherCode": "143",
          "weatherDesc": [
            {
              "value": "Mist"
            }
          ],
          "weatherIconUrl": [
            {
              "value": "https://cdn.worldweatheronline.com/images/wsymbols01_png_64/wsymbol_0006_mist.png"
            }
          ],
          "winddir16Point": "E",
          "winddirDegree": "85",
          "windspeedKmph": "11",
          "windspeedMiles": "7"
        }
      ],
      "maxtempC": "29",
      "maxtempF": "85",
      "mintempC": "25",
      "mintempF": "77",
      "sunHour": "10.3",
      "totalSnow_cm": "0.0",
      "uvIndex": "2"
    }
  ]
}`
	markdown := JSON2Markdown([]byte(json))
	fmt.Println(markdown)
}
